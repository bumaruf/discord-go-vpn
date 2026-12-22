package ui

import (
	"image/color"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

// AdMemory remembers between runs that the person saw the Shade ad, to its end
// or until they left it.
type AdMemory interface {
	Seen() bool
	Remember()
}

type adStage int

const (
	adOff     adStage = iota // Options.Ad is nil: nothing about Shade on screen
	adWaiting                // first opening, before the ad plays
	adPlaying
	adBanner
	adClosed
)

const (
	adFPS = 20
	// adDelay is how long, in frames of the screen, the usual screen shows first.
	adDelay = 15
)

// The ad's beats, in seconds from its start.
const (
	adOpened    = 0.5 // it covers the whole screen
	ringStart   = 0.3
	ringEnd     = 1.4
	sunStart    = 1.2
	sunEnd      = 2.1
	shadeStart  = 2.3
	shadeEnd    = 3.7
	wordStart   = 3.4
	wordEnd     = 4.5
	typingStart = 4.4
	newsStart   = 5.3
	newsEvery   = 0.45
	askStart    = 6.9
	noteStart   = 7.4
	adEnd       = 14.0 // it starts settling into the banner
	adSettled   = adEnd + 0.9
	adOver      = adSettled + 0.5 // the banner has faded in
)

// adState is the ad's place in its timeline. It ticks on its own, twice as
// often as the rest of the screen.
type adState struct {
	stage adStage
	frame int
	// run numbers each time the ad plays, so a tick left from the last one
	// doesn't speed up the next.
	run     int
	palette shadePalette
	back    color.Color // the terminal's background, nil until it answers
	dark    bool
	profile colorprofile.Profile
}

type adFrameMsg struct{ run int }

func newAdState(memory AdMemory) adState {
	ad := adState{dark: true, profile: colorprofile.TrueColor}
	switch {
	case memory == nil:
	case memory.Seen():
		ad.settle()
	default:
		ad.stage = adWaiting
	}
	ad.repaint()
	return ad
}

func (ad *adState) repaint() {
	if ad.profile < colorprofile.ANSI256 {
		ad.palette = newShadePalette(nil, true)
		ad.palette.flat = true
		return
	}
	ad.palette = newShadePalette(ad.back, ad.dark)
}

func (ad *adState) settle() {
	ad.stage = adBanner
	ad.seek(adOver)
}

func (ad *adState) seek(seconds float64) { ad.frame = int(seconds * adFPS) }

func (ad adState) seconds() float64 { return float64(ad.frame) / adFPS }

func (ad adState) tick() tea.Cmd {
	return tea.Tick(time.Second/adFPS, func(time.Time) tea.Msg { return adFrameMsg{ad.run} })
}

// adYields reports whether something on the usual screen needs the person,
// which the ad never covers. A failed connection counts until it is healthy
// again: each new attempt goes through StateStarting with its error kept.
func (m Model) adYields() bool {
	failed := m.status.LastError != nil && m.status.State != supervisor.StateHealthy
	return m.bannerYields() || m.retrying() || failed
}

// bannerYields reports whether the screen is asking for something, failed or
// on its way out.
func (m Model) bannerYields() bool {
	return m.typing() || m.stopping || m.bootErr != nil || m.sess.Restart != ""
}

func (m Model) adOnScreen() bool {
	_, fits := layoutAd(m.width, m.height)
	return m.ad.stage == adPlaying && fits && !m.adYields()
}

// startAdWhenReady plays the first opening's ad once startup handed the tunnel
// over, so it never hides the update or the access step.
func (m *Model) startAdWhenReady() tea.Cmd {
	if m.ad.stage != adWaiting || m.frame < adDelay || m.sess.Tunnel == nil || m.adYields() {
		return nil
	}
	if _, fits := layoutAd(m.width, m.height); !fits {
		m.ad.settle()
		return nil
	}
	return m.playAd()
}

func (m *Model) playAd() tea.Cmd {
	m.ad.stage = adPlaying
	m.ad.frame = 0
	m.ad.run++
	return m.ad.tick()
}

func (m *Model) advanceAd(msg adFrameMsg) tea.Cmd {
	if msg.run != m.ad.run {
		return nil
	}
	if m.ad.stage == adPlaying && !m.adOnScreen() {
		m.ad.settle()
	}
	m.ad.frame++
	if m.ad.stage == adPlaying && m.ad.seconds() == adEnd {
		m.opts.Ad.Remember()
	}
	if m.ad.stage == adPlaying && m.ad.seconds() >= adSettled {
		m.ad.stage = adBanner
	}
	if m.ad.seconds() >= adOver {
		return nil
	}
	return m.ad.tick()
}

// pressAd takes the keys that are the ad's: any skips it while it plays, and
// then a plays it again and x closes the banner.
func (m *Model) pressAd(key string) (cmd tea.Cmd, taken bool) {
	switch {
	case m.adOnScreen():
		if key == "q" {
			return nil, false
		}
		if m.ad.seconds() < adEnd {
			m.ad.seek(adEnd)
			m.opts.Ad.Remember()
		}
		return nil, true
	case key == "x" && m.ad.stage == adBanner:
		m.ad.stage = adClosed
		return nil, true
	case key == "a" && m.canReplayAd():
		return m.playAd(), true
	}
	return nil, false
}

func (m Model) canReplayAd() bool {
	_, fits := layoutAd(m.width, m.height)
	return fits && m.sess.Tunnel != nil && !m.adYields() && (m.ad.stage == adBanner || m.ad.stage == adClosed)
}
