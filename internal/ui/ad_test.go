package ui

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

type fakeMemory struct{ seen bool }

func (f *fakeMemory) Seen() bool { return f.seen }
func (f *fakeMemory) Remember()  { f.seen = true }

type fakeTunnel struct{ status supervisor.Status }

func (f fakeTunnel) Updates() <-chan supervisor.Status { return make(chan supervisor.Status) }
func (f fakeTunnel) Status() supervisor.Status         { return f.status }
func (f fakeTunnel) Reading() supervisor.Reading       { return supervisor.Reading{} }
func (f fakeTunnel) Reconnect()                        {}

func starting() supervisor.Status { return supervisor.Status{State: supervisor.StateStarting} }

func update(m Model, msg tea.Msg) (Model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

// opened is the screen of a run whose ad was seen or not, before startup ends.
func opened(memory AdMemory, width, height int) Model {
	m := New(context.Background(), Options{Version: "v1.1.4", Ad: memory})
	m, _ = update(m, tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

func booted(m Model, st supervisor.Status) Model {
	m, _ = update(m, sessionMsg{sess: Session{Tunnel: fakeTunnel{st}, Profile: "acesso do servidor"}})
	return m
}

// playing is the first opening, seconds into the ad.
func playing(t *testing.T, seconds float64) Model {
	t.Helper()
	m := booted(opened(&fakeMemory{}, 80, 24), starting())
	for range adDelay {
		m, _ = update(m, frameMsg{})
	}
	if !m.adOnScreen() {
		t.Fatal("the ad didn't start")
	}
	return watch(m, seconds)
}

// watch lets the ad's own clock run.
func watch(m Model, seconds float64) Model {
	for range int(seconds * adFPS) {
		m, _ = update(m, adFrameMsg{m.ad.run})
	}
	return m
}

func assertScreen(t *testing.T, m Model, want, not []string) {
	t.Helper()
	screen := screenOf(m)
	for _, s := range want {
		if !strings.Contains(screen, s) {
			t.Errorf("the screen lacks %q:\n%s", s, screen)
		}
	}
	for _, s := range not {
		if strings.Contains(screen, s) {
			t.Errorf("the screen has %q:\n%s", s, screen)
		}
	}
	assertFits(t, screen, m.width)
	if rows := strings.Count(screen, "\n") + 1; rows > m.height {
		t.Errorf("the screen took %d rows in a %d-row window:\n%s", rows, m.height, screen)
	}
}

const bannerText = "O Go VPN vai virar Shade — a v2 chega pela atualização automática"

func TestTheAdPlaysOnceOverTheTunnelComingUp(t *testing.T) {
	memory := &fakeMemory{}
	m := booted(opened(memory, 80, 24), starting())
	for range adDelay - 1 {
		m, _ = update(m, frameMsg{})
	}
	assertScreen(t, m, []string{"iniciando"}, []string{"pular", "Shade"})

	m, _ = update(m, frameMsg{})

	m = watch(m, 9)
	assertScreen(t, m, []string{
		"O Go VPN vai virar Shade · a v2 está chegando", "Salas", "Transferências", "Uma janela de verdade",
		"Peça seu link de convite para criar a sua conta", "atualização automática", "enter pular", "q sair",
	}, []string{"iniciando"})

	// The tunnel comes up behind it.
	m, _ = update(m, statusMsg(healthy()))
	for range celebration {
		m, _ = update(m, frameMsg{})
	}
	if m.phase != phaseDashboard || !m.adOnScreen() {
		t.Fatalf("phase %v with the ad on screen %v; want the dashboard behind the ad", m.phase, m.adOnScreen())
	}

	m = watch(m, adOver-9)
	assertScreen(t, m, []string{bannerText, "conectado", "conexão"}, []string{"pular"})
	if !memory.seen {
		t.Error("the ad played to its end and wasn't remembered")
	}
}

func TestTheNextOpeningsShowOnlyTheBanner(t *testing.T) {
	m := booted(opened(&fakeMemory{seen: true}, 80, 24), healthy())
	for range 10 * celebration {
		m, _ = update(m, frameMsg{})
	}
	assertScreen(t, m, []string{bannerText, "Peça seu link de convite", "conectado", "há 1 min"}, []string{"pular"})
}

func TestWithoutAnAdNothingChanges(t *testing.T) {
	m := booted(opened(nil, 80, 24), healthy())
	for range 10 * celebration {
		m, _ = update(m, frameMsg{})
	}
	for _, key := range []string{"a", "x"} {
		m = pressKey(m, key)
	}
	assertScreen(t, m, []string{"conectado"}, []string{"Shade", "anúncio"})
}

func TestAKeySkipsTheAd(t *testing.T) {
	for _, key := range []string{"enter", "esc", "s", "x"} {
		m := playing(t, 2)
		next, cmd := m.Update(keyPress(key))
		if isQuit(cmd) || next.(Model).stopping {
			t.Errorf("%s quit instead of skipping", key)
		}
		if m = next.(Model); !m.opts.Ad.Seen() {
			t.Errorf("%s skipped the ad and it wasn't remembered", key)
		}
		m = watch(m, adOver-adEnd)
		assertScreen(t, m, []string{bannerText}, []string{"pular"})
	}
}

func TestQuittingWorksDuringTheAd(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		m := pressKey(playing(t, 2), key)
		if !m.stopping || m.adOnScreen() {
			t.Errorf("%s: stopping %v, ad on screen %v; want the usual farewell", key, m.stopping, m.adOnScreen())
		}
		if !m.opts.Ad.Seen() {
			t.Errorf("%s left the ad and it wasn't remembered", key)
		}
	}
}

func TestTheAdNeverCoversWhatNeedsThePerson(t *testing.T) {
	refused := starting()
	refused.State, refused.TokenAsk = supervisor.StateFallback, supervisor.TokenRefused
	failing := supervisor.Status{State: supervisor.StateDegraded, Attempt: 1, LastError: errors.New("o servidor não respondeu")}

	for name, c := range map[string]struct {
		change func(Model) Model
		want   string
		banner bool
	}{
		"a token to type": {func(m Model) Model {
			m.phase, m.sess.ApplyToken = phaseDashboard, func(string) error { return nil }
			m, _ = update(m, statusMsg(refused))
			return m
		}, "Cole um token de conexão novo", false},
		"a failing tunnel": {func(m Model) Model {
			m.phase = phaseDashboard
			m, _ = update(m, statusMsg(failing))
			return m
		}, "o servidor não respondeu", true},
	} {
		t.Run(name, func(t *testing.T) {
			m := c.change(playing(t, 5))
			assertScreen(t, m, []string{c.want}, []string{"pular"})
			m = watch(m, 0.1)
			if m.ad.stage != adBanner {
				t.Errorf("stage %v, want the banner once the ad was cut", m.ad.stage)
			}
			if m.opts.Ad.Seen() {
				t.Error("an ad that was cut was remembered")
			}
			if strings.Contains(screenOf(m), "a anúncio") {
				t.Error("the banner offers a replay that wouldn't play")
			}
			if got := strings.Contains(screenOf(m), bannerText); got != c.banner {
				t.Errorf("banner on screen = %v, want %v:\n%s", got, c.banner, screenOf(m))
			}
		})
	}
}

// Every retry goes through StateStarting again, with the last error kept.
func TestTheAdWaitsForAFailedConnectionToComeUp(t *testing.T) {
	retrying := starting()
	retrying.LastError = errors.New("o servidor não respondeu")
	m := booted(opened(&fakeMemory{}, 80, 24), retrying)
	m.phase = phaseDashboard
	for range 3 * adDelay {
		m, _ = update(m, frameMsg{})
	}
	assertScreen(t, m, []string{"o servidor não respondeu"}, []string{"pular"})

	up := healthy()
	up.LastError = retrying.LastError
	m, _ = update(m, statusMsg(up))
	m, _ = update(m, frameMsg{})
	if !m.adOnScreen() {
		t.Error("the ad didn't play once the tunnel came up")
	}
}

func TestTheAdSaysWhatQuittingDoes(t *testing.T) {
	m := playing(t, 5)
	assertScreen(t, m, []string{"q sair"}, nil)
	m.opts.Detached = true
	assertScreen(t, m, []string{"q fechar (o túnel continua)"}, nil)
}

func TestTheAdIsNotReplayedOverStartup(t *testing.T) {
	m := pressKey(opened(&fakeMemory{seen: true}, 80, 24), "a")
	assertScreen(t, m, []string{"iniciando", "x fechar"}, []string{"pular", "a anúncio"})
}

func TestTheAdWaitsForStartup(t *testing.T) {
	m := opened(&fakeMemory{}, 80, 24)
	m, _ = update(m, askMsg{})
	for range 3 * adDelay {
		m, _ = update(m, frameMsg{})
	}
	assertScreen(t, m, []string{"Cole o token de conexão"}, []string{"pular", "Shade"})

	// An update quits the screen for the new release: no ad in between.
	memory := &fakeMemory{}
	m = opened(memory, 80, 24)
	m, _ = update(m, sessionMsg{sess: Session{Restart: "v2.0.0"}})
	for range celebration - 1 {
		m, _ = update(m, frameMsg{})
	}
	assertScreen(t, m, []string{"versão nova instalada"}, []string{"pular"})
	if memory.seen {
		t.Error("an ad that didn't play was remembered")
	}
}

func TestAWindowTooSmallForTheAdHasOnlyTheUsualScreen(t *testing.T) {
	for _, size := range [][2]int{{79, 24}, {80, 16}, {40, 10}} {
		memory := &fakeMemory{}
		m := booted(opened(memory, size[0], size[1]), healthy())
		for range 10 * celebration {
			m, _ = update(m, frameMsg{})
		}
		m = pressKey(m, "a")
		if screen := screenOf(m); strings.Contains(screen, "Shade") || strings.Contains(screen, "pular") {
			t.Errorf("%v shows the ad:\n%s", size, screen)
		}
		if memory.seen {
			t.Errorf("%v: remembered an ad that didn't fit", size)
		}
	}
}

func TestShrinkingTheWindowEndsTheAd(t *testing.T) {
	m := playing(t, 5)
	m, _ = update(m, tea.WindowSizeMsg{Width: 60, Height: 24})
	assertScreen(t, m, nil, []string{"pular", "Shade"})
	m = watch(m, 0.1)
	m, _ = update(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	assertScreen(t, m, []string{bannerText}, []string{"pular"})
}

func TestTheBannerClosesAndReplays(t *testing.T) {
	m := metered(dashboard(healthy()))
	m.opts.Ad = &fakeMemory{seen: true}
	m.ad = newAdState(m.opts.Ad)
	m.sess.Tunnel = fakeTunnel{healthy()}
	m.width, m.height = 100, 30

	m = pressKey(m, "x")
	assertScreen(t, m, []string{"a anúncio"}, []string{"novidade"})

	m = pressKey(m, "a")
	last := adFrameMsg{m.ad.run - 1}
	m, _ = update(m, last)
	if m.ad.frame != 0 {
		t.Error("a tick left from the last play moved the new one")
	}
	m = watch(m, 9)
	assertScreen(t, m, []string{"pular", "Salas"}, []string{"conexão"})
}

func TestTheBannerNeverCostsTheCardsOrAnError(t *testing.T) {
	m := metered(dashboard(healthy()))
	m.ad = newAdState(&fakeMemory{seen: true})
	m.width = 80
	for height := 17; height <= 45; height++ {
		m.height = height
		assertScreen(t, m, []string{"conexão", "perfil"}, nil)
	}

	m.height = 20
	m.status.LastError = errors.New(strings.Repeat("um erro comprido ", 30))
	assertScreen(t, m, []string{"um erro comprido"}, []string{bannerText})
}

func TestTheMouseFindsTheChartUnderTheBanner(t *testing.T) {
	m := metered(dashboard(healthy()))
	m.width, m.height = 100, 40
	_, plain := m.screen()
	m.ad = newAdState(&fakeMemory{seen: true})
	content, geom := m.screen()
	if geom.x != plain.x || geom.y != plain.y+bannerRows {
		t.Errorf("chart at %+v under the banner, %+v without it", geom, plain)
	}
	if row := strings.Split(content, "\n")[geom.y]; !strings.Contains(row, "↓") {
		t.Errorf("the chart's first row is %q", row)
	}
}

// Every frame fits, on every kind of terminal.
func TestTheAdFitsThroughout(t *testing.T) {
	for name, profile := range map[string]colorprofile.Profile{
		"truecolor": colorprofile.TrueColor, "256": colorprofile.ANSI256, "no color": colorprofile.ASCII,
	} {
		for _, back := range []color.Color{color.Black, color.White} {
			for _, size := range [][2]int{{80, 17}, {80, 24}, {120, 40}} {
				m := playing(t, 0)
				m, _ = update(m, tea.ColorProfileMsg{Profile: profile})
				m, _ = update(m, tea.BackgroundColorMsg{Color: back})
				m, _ = update(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				for m.ad.seconds() < adOver {
					screen := screenOf(m)
					assertFits(t, screen, m.width)
					if rows := strings.Count(screen, "\n") + 1; rows > m.height {
						t.Fatalf("%s %v at %.2fs: %d rows", name, size, m.ad.seconds(), rows)
					}
					m = watch(m, 0.5)
				}
			}
		}
	}
}

func TestTheAdWithoutColors(t *testing.T) {
	m := playing(t, 9)
	m, _ = update(m, tea.ColorProfileMsg{Profile: colorprofile.ASCII})
	content := m.View().Content
	if strings.Contains(content, "38;") || strings.Contains(content, "48;") {
		t.Error("the ad has colours")
	}
	assertScreen(t, m, []string{"█", "Salas", "link de convite"}, []string{"·  ✧"})
}

func TestTheAdTakesTheTerminalsBackground(t *testing.T) {
	m := playing(t, 9)
	m, _ = update(m, tea.BackgroundColorMsg{Color: color.White})
	if p := m.ad.palette; p.back.luminance() < 0.99 || p.text.luminance() > 0.2 {
		t.Errorf("on a white terminal back = %+v and text = %+v", p.back, p.text)
	}
	m, _ = update(m, tea.BackgroundColorMsg{Color: color.RGBA{0x1e, 0x1e, 0x2e, 0xff}})
	if p := m.ad.palette; p.back != tintOf(color.RGBA{0x1e, 0x1e, 0x2e, 0xff}) || p.text.luminance() < 0.8 {
		t.Errorf("on a dark terminal back = %+v and text = %+v", p.back, p.text)
	}
}

func BenchmarkAdFrame(b *testing.B) {
	m := booted(opened(&fakeMemory{}, 200, 60), starting())
	m.playAd()
	m.ad.seek(9)
	for b.Loop() {
		m.View()
	}
}
