package ui

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// span is a stretch of a line in one colour.
type span struct {
	text string
	tint tint
	bold bool
}

// shadeCopy is what the ad and its banner say. It promises only what v2
// delivers (README.md on main).
type shadeCopy struct {
	headline []span
	news     [][]span
	ask      []span
	note     []span

	bannerTitle, bannerHeadline, bannerNews []span
}

func (p shadePalette) texts() shadeCopy {
	return shadeCopy{
		headline: []span{{"O Go VPN vai virar ", p.text, false}, {"Shade", p.text, true}, {" · a v2 está chegando", p.muted, false}},
		news: [][]span{
			{{"◆ ", p.blue, false}, {"Salas", p.text, true}, {" — rede local com os amigos, de onde estiverem; ligue só a que quiser", p.muted, false}},
			{{"◆ ", p.green, false}, {"Transferências", p.text, true}, {" — arquivos direto de um PC para o outro, por código", p.muted, false}},
			{{"◆ ", p.orange, false}, {"Uma janela de verdade", p.text, true}, {" — no lugar deste terminal", p.muted, false}},
		},
		ask:  []span{{"➜ ", p.orange, true}, {"Peça seu ", p.text, true}, {"link de convite", p.blue, true}, {" para criar a sua conta", p.text, true}},
		note: []span{{"A v2 chega sozinha pela atualização automática e pede uma conta para entrar.", p.muted, false}},

		bannerTitle:    []span{{"Shade", p.text, true}, {" v2", p.blue, true}, {" · novidade", p.muted, false}},
		bannerHeadline: []span{{"O Go VPN vai virar Shade", p.text, true}, {" — a v2 chega pela atualização automática", p.muted, false}},
		bannerNews: []span{{"◆ ", p.blue, false}, {"Salas", p.text, false}, {"  ◆ ", p.green, false}, {"Transferências entre PCs", p.text, false},
			{"  ◆ ", p.orange, false}, {"Janela no lugar do terminal", p.text, false}},
	}
}

func widthOf(line []span) int {
	n := 0
	for _, s := range line {
		n += lipgloss.Width(s.text)
	}
	return n
}

// line draws spans faded in by shown, 0..1.
func (p shadePalette) line(spans []span, shown float64) string {
	// The background's own colour isn't invisible where the terminal rounds it.
	if shown <= 0 || p.flat && shown < 0.5 {
		return strings.Repeat(" ", widthOf(spans))
	}
	var b strings.Builder
	for _, s := range spans {
		style := lipgloss.NewStyle().Bold(s.bold)
		if !p.flat {
			style = style.Foreground(p.back.mix(s.tint, clamp(shown)).color())
		}
		b.WriteString(style.Render(s.text))
	}
	return b.String()
}

// typed is the first n runes of spans.
func typed(spans []span, n int) []span {
	var out []span
	for _, s := range spans {
		r := []rune(s.text)
		s.text = string(r[:max(0, min(len(r), n))])
		n -= len(r)
		out = append(out, s)
	}
	return out
}

func centered(s string, contentWidth, width int) string {
	return fit(strings.Repeat(" ", max(0, (width-contentWidth)/2))+s, width)
}

// adLayout is what fits the window: the art's sizes, in pixels, and which
// lines of text stay.
type adLayout struct {
	unit       float64 // the wordmark's font pixel, in halves so strokes land on whole pixels
	diameter   float64
	artRows    int
	news, note bool
}

const (
	artMargin   = 4  // columns left free on each side
	markGap     = 2  // font pixels between the mark and the wordmark
	artW        = 72 // font pixels across the smallest mark and the wordmark
	maxUnit     = 2.5
	adChrome    = 5 // rows without art or text: gaps and footer
	adTextRows  = 2 // the headline and what to ask for
	adNewsRows  = 4
	markStrokes = 1 + 0.9/8 // the mark's outer radius over its ring's
)

// layoutAd reports false where the ad can't be read; neither it nor the banner
// shows there.
func layoutAd(width, height int) (adLayout, bool) {
	for _, l := range []adLayout{{news: true, note: true}, {news: true}, {}} {
		room := height - adChrome - adTextRows
		if l.news {
			room -= adNewsRows
		}
		if l.note {
			room--
		}
		across := float64(width - 2*artMargin)
		l.unit = math.Min(math.Floor(2*math.Min(across/artW, float64(room)/glyphH))/2, maxUnit)
		if l.unit < 1 {
			continue
		}
		l.diameter = min(across-(shadeWordW+2*markGap)*l.unit, float64(2*room-2), 26*l.unit)
		l.artRows = min(room, int(math.Ceil(l.diameter/2))+2)
		return l, true
	}
	return adLayout{}, false
}

// adView draws the ad at t seconds in exactly height rows, faded by shown.
func (p shadePalette) adView(t float64, width, height int, shown float64, quit keyHint) []string {
	l, _ := layoutAd(width, height)
	c := p.texts()

	text := []string{
		// Placed by its full width, so it doesn't slide while it is typed.
		centered(p.line(typed(c.headline, int((t-typingStart)*45)), shown), widthOf(c.headline), width),
	}
	if l.news {
		text = append(text, "")
		widest := 0
		for _, n := range c.news {
			widest = max(widest, widthOf(n))
		}
		for i, n := range c.news {
			start := newsStart + float64(i)*newsEvery
			text = append(text, centered(p.line(n, shown*progress(t, start, start+0.4)), widest, width))
		}
	}
	text = append(text, "", centered(p.line(c.ask, shown*progress(t, askStart, askStart+0.4)), widthOf(c.ask), width))
	if l.note {
		text = append(text, centered(p.line(c.note, shown*progress(t, noteStart, noteStart+0.6)), widthOf(c.note), width))
	}

	body := append([]string{""}, p.adArt(l, t, width, shown)...)
	body = append(append(body, ""), text...)
	foot := []string{"", p.adFooter(t, width, shown, quit)}
	rows := make([]string, max(0, (height-len(foot)-len(body))/2), height)
	rows = append(rows, body...)
	for len(rows) < height-len(foot) {
		rows = append(rows, "")
	}
	return append(rows, foot...)
}

func (p shadePalette) adArt(l adLayout, t float64, width int, shown float64) []string {
	shade := smooth(progress(t, shadeStart, shadeEnd))
	sunrise := smooth(progress(t, sunStart, sunEnd))
	breath := 0.06 * math.Sin(t*2.2) * progress(t, shadeEnd, shadeEnd+1)
	left := math.Round((float64(width) - l.diameter - (shadeWordW+2*markGap)*l.unit) / 2)
	mark := eclipse{
		palette: p,
		cx:      left + l.diameter/2, cy: float64(l.artRows),
		r:          l.diameter / 2 / markStrokes,
		ring:       easeOut(progress(t, ringStart, ringEnd)),
		sunrise:    sunrise,
		terminator: -1 + (crescentCut+1)*shade,
		halo:       sunrise*(0.9-0.7*shade) + 0.6*math.Sin(math.Pi*shade) + breath,
		flare:      bump(t, shadeEnd-0.3, shadeEnd, shadeEnd+0.8),
	}
	word := wordmark{
		palette: p,
		x:       math.Round(left + l.diameter + 2*markGap*l.unit),
		y:       math.Round(mark.cy - glyphH/2*l.unit),
		unit:    l.unit,
		reveal:  -6 + easeOut(progress(t, wordStart, wordEnd))*(shadeWordW+18),
		shine:   shineAt(t),
	}
	pixels := raster(width, l.artRows, func(x, y float64) pixel {
		px := over(word.at(x, y), mark.at(x, y))
		px.alpha *= shown
		return px
	})
	sky := clamp(t/1.2) * shown
	return p.cells(pixels, func(col, row int) string { return p.star(col, row, t, sky) })
}

// shineAt crosses the wordmark once it is whole, and again every few seconds.
func shineAt(t float64) float64 {
	const first, every, crossing = wordEnd + 0.4, 3.5, 1.2
	since := math.Mod(t-first, every)
	if t <= first || since >= crossing {
		return -1
	}
	return -8 + since/crossing*(shadeWordW+16)
}

// star is the sparse sky behind the mark, the same for a given cell.
func (p shadePalette) star(col, row int, t, sky float64) string {
	n := uint32(col*73856093) ^ uint32(row*19349663)
	n ^= n >> 13
	n *= 0x5bd1e995
	n ^= n >> 15
	if p.flat || sky <= 0 || n%1000 >= 22 {
		return " "
	}
	glyph := "·"
	if n%9 == 0 {
		glyph = "✧"
	}
	twinkle := 0.45 + 0.35*math.Sin(t*1.6+float64(n%628)/100)
	return paint(p.back.mix(p.muted, twinkle*sky).color(), glyph)
}

func (p shadePalette) keys(hints []keyHint) []span {
	var out []span
	for i, h := range hints {
		if i > 0 {
			out = append(out, span{"  ·  ", p.muted, false})
		}
		out = append(out, span{h.key, p.text, true}, span{" " + h.what, p.muted, false})
	}
	return out
}

// adFooter has the keys and how much of the ad is left.
func (p shadePalette) adFooter(t float64, width int, shown float64, quit keyHint) string {
	const barW = 14
	keys := p.keys([]keyHint{{"enter", "pular"}, quit})
	left := int(math.Round(barW * (1 - progress(t, 0, adEnd))))
	bar := []span{
		{strings.Repeat("━", left), p.back.mix(p.blue, 0.6), false},
		{strings.Repeat("─", barW-left), p.back.mix(p.muted, 0.45), false},
	}
	gap := max(1, width-2-widthOf(keys)-barW)
	return " " + p.line(keys, shown) + strings.Repeat(" ", gap) + p.line(bar, shown)
}

const bannerRows = 5

var replayHint = keyHint{"a", "anúncio"}

// miniMark is Shade's mark at the banner's size, two pixel rows to a text row:
// too small for the raster to read.
var miniMark = [6]string{
	"..####..",
	".#...##.",
	"#....###",
	"#....###",
	".#...##.",
	"..####..",
}

// banner is what the ad leaves above the usual screen.
func (m Model) banner() []string {
	p := m.ad.palette
	c := p.texts()
	shown := smooth(progress(m.ad.seconds(), adSettled, adOver))
	border := func(s string) string {
		return p.line([]span{{s, tintOf(m.theme.border).mix(p.blue, 0.25), false}}, 1)
	}
	hints := []keyHint{{"x", "fechar"}}
	if m.canReplayAd() {
		hints = append([]keyHint{replayHint}, hints...)
	}
	keys := p.keys(hints)
	rule := func(label []span) string { return strings.Repeat("─", max(0, m.width-widthOf(label)-5)) }

	rows := []string{border("╭─ ") + p.line(c.bannerTitle, 1) + border(" "+rule(c.bannerTitle)+"╮")}
	for i, text := range [][]span{c.bannerHeadline, c.bannerNews, c.ask} {
		var mark strings.Builder
		for x := range miniMark[0] {
			mark.WriteString(halfBlock(miniMark[2*i][x] == '#', miniMark[2*i+1][x] == '#'))
		}
		body := p.line([]span{{mark.String(), p.text, false}}, shown) + "  " + p.line(text, shown)
		rows = append(rows, border("│ ")+fit(body, m.width-2*cardChrome)+border(" │"))
	}
	return append(rows, border("╰"+rule(keys)+" ")+p.line(keys, 1)+border(" ─╯"))
}

// panelUnderBanner is the usual screen below the banner, whose rows may cost it
// the mascot, to keep the chart, and then the chart. Where they would cost
// anything else it reports false.
func (m Model) panelUnderBanner() ([]string, chartGeom, bool) {
	if _, fits := layoutAd(m.width, m.height); !fits || m.bannerYields() {
		return nil, chartGeom{}, false
	}
	m.height -= bannerRows
	for _, omit := range []map[string]bool{{}, {cutMascot: true}} {
		rows, geom := m.render(omit)
		roomy := geom.w > 0 || m.phase == phaseBoot || omit[cutMascot]
		if len(rows) <= m.height && roomy {
			return indent(rows), geom.moved(1, bannerRows), true
		}
	}
	return nil, chartGeom{}, false
}

// adScreen drops the ad over the usual screen, then shrinks it into the banner
// while the usual screen rises back under it.
func (m Model) adScreen() []string {
	t := m.ad.seconds()
	height, shown := m.height, 1.0
	var behind []string
	switch {
	case t < adOpened:
		height = int(float64(m.height) * smooth(progress(t, 0, adOpened)))
		behind, _ = m.panel()
	case t > adEnd:
		settling := smooth(progress(t, adEnd, adSettled))
		shown = 1 - settling
		var final int
		if rows, _, ok := m.panelUnderBanner(); ok {
			behind, final = rows, bannerRows
		} else {
			behind, _ = m.panel()
		}
		height -= int(float64(m.height-final) * settling)
	}
	ad := m.ad.palette.adView(t, m.width, m.height, shown, m.quitHint())
	top := (m.height - height) / 2
	return append(ad[top:top+height:top+height], behind[:min(len(behind), m.height-height)]...)
}
