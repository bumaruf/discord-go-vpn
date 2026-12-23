package supervisor

import (
	"context"
	"errors"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/discord"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/transport"
	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

// session holds what one successful connection owns.
type session struct {
	source *profile.Source
	tr     transport.Transport
}

func (s *session) close() {
	if s == nil {
		return
	}
	// Transport before profile: closing the lease first would leave the tunnel
	// pointed at a peer the server already removed.
	if s.tr != nil {
		s.tr.Close()
	}
	if s.source != nil {
		s.source.Close()
	}
}

// Run holds the tunnel up until the context is cancelled. It only returns when
// asked to stop -- every failure in between is handled, not returned.
func (s *Supervisor) Run(ctx context.Context) {
	defer s.closeUpdates()

	var current *session
	// closed says Discord didn't open in the last tunnel, which had closed it.
	closed := false
	defer func() {
		current.close()
		if s.initial != nil {
			s.initial.Close()
		}
		outside := s.Status().HandedBack() && !closed
		s.set(func(st *Status) { st.State = StateStopped })
		if !outside && !s.leaveClosed.Load() {
			_, _ = s.restartDiscord(s.opts.DiscordPath)
		}
	}()

	backoff := backoffStart

	for {
		if ctx.Err() != nil {
			return
		}

		sess, step, err := s.connect(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			// An account that is refused signs in again: no token helps it.
			byAccount := s.currentProvision().Session != ""
			byToken := s.leasing() && !byAccount
			if why := profile.SessionRefusal(err); why != nil && byAccount {
				err = why
			}
			s.set(func(st *Status) {
				st.Failures++
				st.Attempt++
				st.LastError, st.LastErrorAt = err, time.Now()
				if st.Failures >= s.opts.MaxFailures {
					st.State = StateFallback
				} else {
					st.State = StateDegraded
				}
				st.TokenAsk = tokenAsk(byToken, err, st.Failures >= s.opts.MaxFailures)
			})
			if s.Status().State == StateFallback && !profile.Expected(err) {
				s.opts.Reports.ReportOnline(errorreport.TunnelGaveUp, step, err)
			}

			if s.Status().State == StateFallback && s.Status().DiscordTunneled {
				if _, err := s.restartDiscord(s.opts.DiscordPath); err == nil {
					s.set(func(st *Status) { st.DiscordTunneled = false })
				}
			}

			alive, nudged := s.wait(ctx, backoff, s.nudge)
			if !alive {
				return
			}
			// A nudge says the network changed, so the backoff built up for the
			// old one starts over.
			if nudged {
				backoff = backoffStart
			} else {
				backoff = min(backoff*2, backoffMax)
			}
			continue
		}

		current = sess
		backoff = backoffStart

		// Discord is never inside a new session yet: after a drop it is still in
		// the closed netns on Linux, and on Windows its connections left through
		// the normal network while no filter was up.
		if s.leaveClosed.Swap(false) {
			// As it was when the person quit it in the tunnel.
			s.set(func(st *Status) { st.DiscordTunneled = true })
		} else {
			s.set(func(st *Status) { st.OpeningDiscord = true })
			_, err = sess.tr.Open(s.opts.DiscordPath)
			closed = err != nil
			s.set(func(st *Status) {
				st.DiscordTunneled, st.OpeningDiscord = err == nil, false
				switch {
				case errors.Is(err, discord.ErrNotFound):
					st.Warning = "não encontrei o Discord instalado"
				case err != nil:
					st.Warning = "não consegui abrir o Discord no túnel: " + errtext.Translate(err)
				}
			})
			if err != nil && !errors.Is(err, discord.ErrNotFound) {
				s.opts.Reports.Report(errorreport.DiscordNotOpened, "open", err)
			}
		}

		s.set(func(st *Status) {
			st.State = StateHealthy
			st.Failures = 0
			st.LastError = nil
			st.TokenAsk = TokenFine
			st.Endpoint, st.Address = describe(sess.source.Config)
		})
		s.useMeter(sess.tr)

		// This connection already served a nudge sent while connecting; left in
		// the channel, it would skip the next backoff.
		drain(s.nudge)

		s.watch(ctx, sess)

		empty := s.opts.Leave != nil && s.Empty()
		s.useMeter(nil)
		s.set(func(st *Status) { st.Endpoint, st.Address = "", "" })
		// Closed before the next attempt: both transports tear down by fixed
		// name (the netns, every wiresock-client.exe), so a later Close would
		// take the replacement tunnel down, and the lease would stay held.
		current.close()
		current = nil
		if ctx.Err() == nil && s.opts.Leave != nil && s.opts.Leave(empty) {
			return
		}
	}
}

// describe names where the session leads, for the screen.
func describe(cfg *wg.Config) (endpoint, address string) {
	if cfg == nil {
		return "", ""
	}
	if len(cfg.Addresses) > 0 {
		address = cfg.Addresses[0].String()
	}
	return cfg.Peer.Endpoint, address
}

// tokenAsk decides whether another token could get this attempt in. A refusal
// says so outright; repeated failures with no answer are asked about only once
// the retries have been given up on, since a server that is down looks the same
// as a token carrying the wrong address.
func tokenAsk(byToken bool, err error, gaveUp bool) TokenAsk {
	switch {
	case !byToken:
		return TokenFine
	case profile.IsRefusal(err):
		return TokenRefused
	case gaveUp:
		return TokenUnanswered
	default:
		return TokenFine
	}
}

// statusReporter keeps what a transport reports in the status, which is how
// the app and the Android app read it.
type statusReporter struct{ s *Supervisor }

func (r statusReporter) Progress(msg string) { r.s.set(func(st *Status) { st.Progress = msg }) }
func (r statusReporter) Warn(msg string)     { r.s.set(func(st *Status) { st.Warning = msg }) }

// connect brings up one attempt: profile, transport, route check. step is the one that failed.
func (s *Supervisor) connect(ctx context.Context) (sess *session, step string, err error) {
	s.set(func(st *Status) { st.State, st.Progress, st.Warning = StateStarting, "", "" })
	defer s.set(func(st *Status) { st.Progress = "" })

	source := s.initial
	s.initial = nil
	if source == nil {
		if source, err = s.openProfile(s.opts.ConfigPath, s.currentProvision()); err != nil {
			return nil, "lease", err
		}
	}

	tr, err := s.newTransport(s.opts.Mode, statusReporter{s})
	if err != nil {
		source.Close()
		return nil, "transport", err
	}

	if err := tr.Start(source.Config); err != nil {
		source.Close()
		return nil, "start", err
	}

	sess = &session{source: source, tr: tr}

	if err := tr.Ready(); err != nil {
		sess.close()
		return nil, "ready", err
	}

	return sess, "", nil
}

// watch probes the live tunnel and returns as soon as it stops answering.
func (s *Supervisor) watch(ctx context.Context, sess *session) {
	health := time.NewTicker(s.opts.ProbeEvery)
	defer health.Stop()

	rttCtx, stopRTT := context.WithCancel(ctx)
	defer stopRTT()
	go s.measureRTT(rttCtx)

	for {
		select {
		case <-ctx.Done():
			return

		case err := <-sess.source.RenewFailures:
			s.set(func(st *Status) { st.LastError, st.LastErrorAt = err, time.Now() })
			// Any other failure leaves the lease the rest of its TTL for a later
			// renewal to succeed; reconnecting would drop a working tunnel.
			if errors.Is(err, profile.ErrLeaseLost) {
				return
			}

		case <-health.C:
			// Only liveness can be checked: the transports capture Discord's
			// processes, not this one, so a route probe from here would take
			// the normal network.
			if err := sess.tr.Ready(); err != nil {
				s.set(func(st *Status) { st.LastError, st.LastErrorAt = err, time.Now() })
				return
			}
		}
	}
}

// sleepCtx waits d, or less when ctx is cancelled or a nudge arrives.
func sleepCtx(ctx context.Context, d time.Duration, nudge <-chan struct{}) (alive, nudged bool) {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-ctx.Done():
		return false, false
	case <-nudge:
		return true, true
	case <-t.C:
		return true, false
	}
}

func drain(nudge <-chan struct{}) {
	select {
	case <-nudge:
	default:
	}
}
