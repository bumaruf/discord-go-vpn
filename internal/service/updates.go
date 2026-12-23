//go:build (linux && !android) || windows

package service

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// Updates is update.Updater. The service never calls Install while a Download runs.
type Updates interface {
	Download(ctx context.Context, channel update.Channel, progress update.Progress) (version string, err error)
	Install() (*update.Installed, error)
}

const (
	lookEvery = time.Hour
	// lookSpread is how much the gap between two looks varies, so the computers don't all ask
	// GitHub at once.
	lookSpread = 20 * time.Minute
	// lookAgainAfter is how old the last look is when a window connecting asks for another, and
	// startLookAfter, when a tunnel start does.
	lookAgainAfter = 10 * time.Minute
	startLookAfter = time.Minute
	// A look that failed is tried again after retryFirst, doubling up to lookEvery.
	retryFirst = time.Minute
	// startWait is how long a tunnel start waits for the look and its download, which go on
	// after it.
	startWait = 30 * time.Second

	// reportFailures is how many failures in a row are more than a bad moment: with retryFirst
	// doubling, half an hour of them.
	reportFailures = 5

	updatesTick = time.Minute
	// The rooms are quiet after quietFor without a game: roomPacketsInUse a second, over a tick.
	// Less than that is what idle PCs chat, or something that survives the seconds of an update.
	// So is a tunnel where nothing runs, as after the person quit Discord.
	quietFor         = 5 * time.Minute
	roomPacketsInUse = 2

	// closedFile tells the service that comes back that the person had quit Discord, while it is
	// younger than closedFor: its tunnel comes back without opening it.
	closedFile = "discord-closed"
	closedFor  = 2 * time.Minute
)

// updatesSpeed divides every wait above but startWait. The end-to-end tests set it (-X).
var updatesSpeed = "1"

func paced(d time.Duration) time.Duration {
	speed, err := strconv.Atoi(updatesSpeed)
	if err != nil || speed < 1 {
		return d
	}
	return d / time.Duration(speed)
}

// updating is what the service knows of newer releases. Service.mu guards it.
type updating struct {
	// ready is the version downloaded, waiting for a moment that interrupts nobody.
	ready string
	look  *look // the one under way
	// next and last are on the wall clock: the monotonic one stops while the computer sleeps.
	next, last time.Time
	failures   int
	// awaited says a tunnel start waits for the look, and told is the last it said of it.
	awaited bool
	told    string
	rooms   roomUse
	// emptySince is since when nothing was seen running in the tunnel; zero when something was.
	emptySince time.Time
}

// moment is when an update asks to be installed.
type moment int

const (
	anytime moment = iota
	// tunnelStart is before the tunnel of a start exists.
	tunnelStart
	// tunnelDropped is supervisor.Options.Leave's.
	tunnelDropped
)

type look struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func wallClock() time.Time { return time.Now().Round(0) }

// passed says d went by since t. A clock set back counts, or it would wait for the old time.
func passed(t, now time.Time, d time.Duration) bool {
	gone := now.Sub(t)
	return gone < 0 || gone >= d
}

// keepUpdated looks for newer releases with nobody asking, and installs one when it can.
func (s *Service) keepUpdated() {
	if s.opts.Updates == nil {
		return
	}
	tick := time.NewTicker(paced(updatesTick))
	defer tick.Stop()
	for {
		s.mu.Lock()
		s.measureRooms()
		if now := wallClock(); !now.Before(s.updates.next) || s.updates.next.Sub(now) > 2*lookEvery {
			s.lookForUpdate()
		}
		s.mu.Unlock()
		s.installUpdate(anytime, s.discordClosed())
		select {
		case <-s.ctx.Done():
			return
		case <-s.quit:
			return
		case <-tick.C:
		case <-s.wake:
		}
	}
}

// reconsiderUpdate has keepUpdated look again at what holds an update. It never blocks.
func (s *Service) reconsiderUpdate() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// lookForUpdate starts a look, or joins the one under way. Callers hold mu.
func (s *Service) lookForUpdate() {
	if s.updates.look != nil || s.restart != nil {
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	l := &look{cancel: cancel, done: make(chan struct{})}
	s.updates.look = l
	channel := update.SavedChannel()
	go func() {
		version, err := s.opts.Updates.Download(ctx, channel, s.tellDownload)
		s.mu.Lock()
		dropped := ctx.Err() != nil
		s.updates.finish(version, err, dropped)
		if err != nil && !dropped && s.updates.failures >= reportFailures {
			s.reportUpdate("download", err)
		}
		s.mu.Unlock()
		cancel()
		close(l.done)
		s.reconsiderUpdate()
	}()
}

// finish takes the end of a look; dropped is one that says nothing, as when the channel changed.
func (u *updating) finish(version string, err error, dropped bool) {
	now := wallClock()
	u.look = nil
	switch {
	case dropped:
		u.next = now
		return
	case err != nil:
		u.next = now.Add(paced(min(retryFirst<<min(u.failures, 10), lookEvery)))
		u.failures++
	default:
		u.ready = version
		if version == "" {
			// Another version may still fail to install.
			u.failures = 0
		}
		u.next = now.Add(paced(lookEvery - lookSpread/2 + rand.N(lookSpread)))
	}
	u.last = now
}

// clientConnected looks for an update for a window that just opened. Callers hold mu.
func (u *updating) clientConnected() {
	if now := wallClock(); passed(u.last, now, paced(lookAgainAfter)) {
		u.next = now
	}
}

// channelChanged drops what was found for the other channel; the next look is for the new one.
// Callers hold mu.
func (u *updating) channelChanged() {
	if u.ready != "" {
		u.next = wallClock()
	}
	u.ready, u.last = "", time.Time{}
	if u.look != nil {
		u.look.cancel()
	}
}

// updateFirst gives a newer release up to startWait before the tunnel exists, when installing
// it cuts no call, and says whether the service leaves for it. A look that takes longer goes on
// and its release waits for the tunnel to end.
func (s *Service) updateFirst(ctx context.Context) bool {
	if s.opts.Updates == nil {
		return false
	}
	s.mu.Lock()
	if s.updates.ready == "" && passed(s.updates.last, wallClock(), paced(startLookAfter)) {
		s.lookForUpdate()
	}
	l := s.updates.look
	s.updates.awaited = l != nil
	s.mu.Unlock()
	if l != nil {
		s.tellStart("Procurando atualização…")
		timeout := time.NewTimer(startWait)
		select {
		case <-l.done:
		case <-ctx.Done():
		case <-timeout.C:
		}
		timeout.Stop()
		s.tellStart("")
		s.mu.Lock()
		s.updates.awaited, s.updates.told = false, ""
		s.mu.Unlock()
	}
	return ctx.Err() == nil && s.installUpdate(tunnelStart, false)
}

func (s *Service) tellDownload(version string, done, total int64) {
	if total > 0 {
		s.tellStart(fmt.Sprintf("Baixando a versão %s (%d%%)…", version, 100*done/total))
	}
}

// tellStart shows the clients what a tunnel start waits for.
func (s *Service) tellStart(progress string) {
	s.mu.Lock()
	if !s.updates.awaited || progress == s.updates.told {
		s.mu.Unlock()
		return
	}
	s.updates.told = progress
	status := &control.Status{State: supervisor.StateStarting, Progress: progress}
	s.status = status
	s.mu.Unlock()
	s.broadcast(control.Event{Status: status})
}

// installUpdate puts the downloaded release in place and has the service leave for it, unless
// that would interrupt someone. closed says the tunnel is up without Discord, which then stays
// closed.
func (s *Service) installUpdate(when moment, closed bool) bool {
	// Held to the end: a request arriving meanwhile finds the service leaving, or as it was.
	s.mu.Lock()
	if s.updates.ready == "" || s.updates.look != nil || s.restart != nil || s.inUse(when, closed) {
		s.mu.Unlock()
		return false
	}
	if closed && !rememberDiscordClosed() {
		s.mu.Unlock()
		return false
	}
	s.updates.ready = ""
	installed, err := s.opts.Updates.Install()
	if closed && installed != nil {
		s.sup.LeaveClosed()
	}
	if err != nil || installed == nil {
		_ = tookDiscordClosed()
		s.updates.finish("", err, err == nil)
		if err != nil && s.updates.failures >= reportFailures {
			s.reportUpdate("install", err)
		}
		s.mu.Unlock()
		return false
	}
	s.restart = installed
	s.mu.Unlock()
	s.endStart(&control.Session{Restart: installed.Version})
	s.stopServing.Do(func() { close(s.quit) })
	return true
}

// discordClosed says nothing ran in the tunnel for quietFor, while an update waits for that.
func (s *Service) discordClosed() bool {
	s.mu.Lock()
	sup := s.sup
	if s.updates.ready == "" || s.phase != control.PhaseRunning {
		sup = nil
	}
	s.mu.Unlock()
	// Not under mu: it lists the system's processes.
	empty := sup != nil && sup.Empty()
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	switch {
	case !empty || s.sup != sup:
		s.updates.emptySince = time.Time{}
		return false
	case s.updates.emptySince.IsZero():
		s.updates.emptySince = now
	}
	return now.Sub(s.updates.emptySince) >= paced(quietFor)
}

func rememberDiscordClosed() bool { return appdir.WriteFile(closedFile, nil) == nil }

// tookDiscordClosed says the last service left for an update just now with Discord closed, and
// forgets it.
func tookDiscordClosed() bool {
	path, err := appdir.Path(closedFile)
	if err != nil {
		return false
	}
	info, err := os.Stat(path)
	_ = os.Remove(path)
	return err == nil && time.Since(info.ModTime()) < closedFor
}

// inUse says a restart now would interrupt someone. A tunnel with Discord open always does:
// restarting closes and reopens it, and nothing tells one the person reads from one they left
// open. closed says it isn't open. Callers hold mu.
func (s *Service) inUse(when moment, closed bool) bool {
	tunnel := s.phase != control.PhaseIdle && when != tunnelStart
	if tunnel && !closed && when != tunnelDropped && (s.sup == nil || !s.sup.Status().HandedBack()) {
		return true
	}
	if s.passes > 0 {
		return true
	}
	rooms := s.rooms.up()
	if !rooms && !tunnel {
		return false
	}
	// Only a window brings back what was on: the service keeps no account.
	return len(s.clients) == 0 || rooms && s.updates.rooms.inUse(s.rooms.sup.Packets(), time.Now())
}

func (s *Service) measureRooms() {
	if s.rooms.up() {
		s.updates.rooms.measure(s.rooms.sup.Packets(), time.Now())
	}
}

// roomUse tells a game in the rooms from PCs left alone, by the packets counted since a
// connection began.
type roomUse struct {
	since time.Time // the current measure's start
	count uint64
	last  time.Time // when the last measure that found a game ended
}

func (u *roomUse) start(now time.Time) { u.since, u.count = now, 0 }

func (u *roomUse) measure(count uint64, now time.Time) {
	took := now.Sub(u.since)
	// A tick may come a little early for the last one.
	if took < paced(updatesTick)*9/10 {
		return
	}
	if float64(count-u.count) >= roomPacketsInUse*took.Seconds() {
		u.last = now
	}
	u.since, u.count = now, count
}

func (u *roomUse) inUse(count uint64, now time.Time) bool {
	return !u.last.IsZero() && now.Sub(u.last) < paced(quietFor) ||
		float64(count-u.count) >= roomPacketsInUse*paced(updatesTick).Seconds()
}
