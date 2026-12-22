package ui

import (
	"image/color"
	"math"

	"charm.land/lipgloss/v2"
)

// shadePalette is Shade's colours over the terminal's background, which
// everything in the ad fades from.
type shadePalette struct {
	back, text, muted   tint
	blue, green, orange tint
	shine               tint // the highlight crossing the wordmark
	// flat draws plain shapes: the terminal has too few colours to blend.
	flat bool
}

// newShadePalette takes Shade's own colours, which are dark only, and darkens
// them where the background is light. A nil back is a terminal that didn't say.
func newShadePalette(back color.Color, dark bool) shadePalette {
	c := func(light, onDark string) tint {
		return tintOf(lipgloss.LightDark(dark)(lipgloss.Color(light), lipgloss.Color(onDark)))
	}
	p := shadePalette{
		back:   c("#FFFFFF", "#000000"),
		text:   c("#171717", "#EDEDED"),
		muted:  c("#5F5F5F", "#A1A1A1"),
		blue:   c("#0B6BCB", "#52A8FF"),
		green:  c("#248046", "#45D483"),
		orange: c("#B26B00", "#F5A623"),
		shine:  c("#4DA3FF", "#BFE0FF"),
	}
	if back != nil {
		p.back = tintOf(back)
	}
	return p
}

// crescentCut is where the terminator stops, as a share of the radius: what is
// lit past it is the crescent of Shade's mark.
const crescentCut = 4.5 / 8

// eclipse is Shade's mark, a ring with a crescent, in motion.
type eclipse struct {
	palette    shadePalette
	cx, cy, r  float64
	ring       float64 // 0..1 of the ring traced, clockwise from the top
	sunrise    float64 // 0..1 of the disk lit, from the bottom
	terminator float64 // -1 lights the whole disk, crescentCut leaves the crescent
	halo       float64
	flare      float64 // the sparkle on the crescent's thickest point
}

// eclipseReach is how far from the centre, in radii, the halo and the flare
// still show; past it at skips the work, which is most of a wide window's frame.
const eclipseReach = 1.7

func (e eclipse) at(x, y float64) pixel {
	dx, dy := x-e.cx, y-e.cy
	if math.Abs(dx) > eclipseReach*e.r || math.Abs(dy) > eclipseReach*e.r {
		return pixel{}
	}
	d := math.Hypot(dx, dy)
	return over(e.flareAt(dx, dy), over(e.ringAt(dx, dy, d), over(e.diskAt(dx, dy, d), e.haloAt(d))))
}

func (e eclipse) haloAt(d float64) pixel {
	if e.halo <= 0 || d <= e.r {
		return pixel{}
	}
	return pixel{e.palette.blue.mix(e.palette.text, 0.55), e.halo * 0.2 * math.Exp(-(d-e.r)/(0.3*e.r))}
}

func (e eclipse) diskAt(dx, dy, d float64) pixel {
	horizon := e.r - 2.1*e.r*e.sunrise
	if e.sunrise <= 0 || d >= e.r || dy <= horizon {
		return pixel{}
	}
	if dx <= e.terminator*math.Sqrt(e.r*e.r-dy*dy) {
		return pixel{}
	}
	warmth := 0.85 * clamp(1-(dy-horizon)/(1.2*e.r)) * (1 - e.sunrise)
	return pixel{e.palette.text.mix(e.palette.orange, warmth), 1}
}

func (e eclipse) ringAt(dx, dy, d float64) pixel {
	stroke := 0.9 * e.r / 8
	if e.ring <= 0 || math.Abs(d-e.r) >= stroke {
		return pixel{}
	}
	angle := math.Atan2(dx, -dy)
	if angle < 0 {
		angle += 2 * math.Pi
	}
	head := e.ring * 2 * math.Pi
	switch {
	case angle > head:
		return pixel{}
	case e.ring < 1:
		return pixel{e.palette.text.mix(e.palette.blue, 0.8*clamp(1-(head-angle)/1.2)), 1}
	}
	return pixel{e.palette.text, 1}
}

func (e eclipse) flareAt(dx, dy float64) pixel {
	if e.flare <= 0 {
		return pixel{}
	}
	fx, fy := dx-e.r, dy
	arm := 0.24 * e.r
	core := 0.12 * e.r
	spark := math.Exp(-(fx*fx+fy*fy)/(2*core*core)) +
		math.Exp(-fy*fy/0.3)*math.Exp(-math.Abs(fx)/arm) +
		math.Exp(-fx*fx/0.3)*math.Exp(-math.Abs(fy)/arm)
	return pixel{e.palette.text.mix(e.palette.orange, 0.45), e.flare * clamp(spark)}
}

const (
	glyphW, glyphH, glyphGap = 8, 10, 2
	shadeWord                = "SHADE"
	shadeWordW               = 5*(glyphW+glyphGap) - glyphGap
)

var shadeFont = map[byte][glyphH]string{
	'S': {
		".######.",
		"########",
		"##......",
		"##......",
		"#######.",
		".#######",
		"......##",
		"......##",
		"########",
		".######.",
	},
	'H': {
		"##....##",
		"##....##",
		"##....##",
		"##....##",
		"########",
		"########",
		"##....##",
		"##....##",
		"##....##",
		"##....##",
	},
	'A': {
		".######.",
		"########",
		"##....##",
		"##....##",
		"########",
		"########",
		"##....##",
		"##....##",
		"##....##",
		"##....##",
	},
	'D': {
		"######..",
		"#######.",
		"##...###",
		"##....##",
		"##....##",
		"##....##",
		"##....##",
		"##...###",
		"#######.",
		"######..",
	},
	'E': {
		"########",
		"########",
		"##......",
		"##......",
		"######..",
		"######..",
		"##......",
		"##......",
		"########",
		"########",
	},
}

// wordmark is "SHADE" in block letters; reveal and shine count font columns.
type wordmark struct {
	palette shadePalette
	x, y    float64
	unit    float64 // pixels per font pixel
	reveal  float64 // how far the letters are uncovered, left to right
	shine   float64 // where the highlight is; negative for none
}

func (w wordmark) at(x, y float64) pixel {
	fx, fy := (x-w.x)/w.unit, (y-w.y)/w.unit
	if fx < 0 || fy < 0 || fy >= glyphH || fx >= shadeWordW || fx > w.reveal {
		return pixel{}
	}
	letter, col := int(fx)/(glyphW+glyphGap), int(fx)%(glyphW+glyphGap)
	if col >= glyphW || shadeFont[shadeWord[letter]][int(fy)][col] != '#' {
		return pixel{}
	}
	out := pixel{w.palette.text.mix(w.palette.muted, 0.6*fy/glyphH), 1}
	if front := w.reveal - fx; front < 8 {
		out.tint = out.mix(w.palette.blue, 1-front/8)
		out.alpha = clamp(front / 3)
	}
	if w.shine >= 0 {
		band := fx + 0.6*fy - w.shine
		out.tint = out.mix(w.palette.shine, 0.85*math.Exp(-band*band/6))
	}
	return out
}
