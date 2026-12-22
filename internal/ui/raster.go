package ui

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// tint is a colour in 0..1 channels, for blending.
type tint struct{ r, g, b float64 }

func tintOf(c color.Color) tint {
	r, g, b, _ := c.RGBA()
	return tint{float64(r) / 0xffff, float64(g) / 0xffff, float64(b) / 0xffff}
}

func (c tint) mix(o tint, p float64) tint {
	return tint{c.r + (o.r-c.r)*p, c.g + (o.g-c.g)*p, c.b + (o.b-c.b)*p}
}

func (c tint) scale(f float64) tint { return tint{c.r * f, c.g * f, c.b * f} }

func (c tint) add(o tint) tint { return tint{c.r + o.r, c.g + o.g, c.b + o.b} }

func (c tint) luminance() float64 { return 0.3*c.r + 0.59*c.g + 0.11*c.b }

func (c tint) color() color.Color {
	channel := func(v float64) uint8 { return uint8(math.Round(clamp(v) * 255)) }
	return color.RGBA{channel(c.r), channel(c.g), channel(c.b), 255}
}

// pixel is a tint and how much of it covers what is behind, 0..1.
type pixel struct {
	tint
	alpha float64
}

func over(top, bottom pixel) pixel {
	below := bottom.alpha * (1 - top.alpha)
	alpha := top.alpha + below
	if alpha <= 0 {
		return pixel{}
	}
	return pixel{top.scale(top.alpha).add(bottom.scale(below)).scale(1 / alpha), alpha}
}

// supersampling is how many samples a side each pixel averages, so edges come
// out anti-aliased.
const supersampling = 3

// raster draws at into rows of half-block cells, two square pixels each.
func raster(width, rows int, at func(x, y float64) pixel) [][]pixel {
	const samples = supersampling * supersampling
	pixels := make([][]pixel, 2*rows)
	for py := range pixels {
		pixels[py] = make([]pixel, width)
		for px := range width {
			var sum tint
			var alpha float64
			for s := range samples {
				p := at(float64(px)+(float64(s%supersampling)+0.5)/supersampling,
					float64(py)+(float64(s/supersampling)+0.5)/supersampling)
				sum = sum.add(p.scale(p.alpha))
				alpha += p.alpha
			}
			if alpha > 0 {
				pixels[py][px] = pixel{sum.scale(1 / alpha), alpha / samples}
			}
		}
	}
	return pixels
}

// cells turns pixels into text rows blended onto the terminal's background;
// empty draws the cells nothing covers.
func (p shadePalette) cells(pixels [][]pixel, empty func(col, row int) string) []string {
	const visible = 0.07
	drawn := func(px pixel) bool {
		if p.flat {
			return px.alpha > 0.45 && px.luminance() > 0.35
		}
		return px.alpha > visible
	}
	// Blending in sRGB darkens edges; lifting the coverage makes up for it.
	lit := func(px pixel) color.Color { return p.back.mix(px.tint, math.Pow(px.alpha, 0.7)).color() }

	out := make([]string, len(pixels)/2)
	for row := range out {
		var b strings.Builder
		for col, top := range pixels[2*row] {
			bottom := pixels[2*row+1][col]
			switch block := halfBlock(drawn(top), drawn(bottom)); {
			case block == " ":
				b.WriteString(empty(col, row))
			case p.flat:
				b.WriteString(block)
			case block == "█":
				b.WriteString(lipgloss.NewStyle().Foreground(lit(top)).Background(lit(bottom)).Render("▀"))
			case block == "▀":
				b.WriteString(paint(lit(top), block))
			default:
				b.WriteString(paint(lit(bottom), block))
			}
		}
		out[row] = b.String()
	}
	return out
}

func clamp(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// progress maps t in [from, to] to 0..1.
func progress(t, from, to float64) float64 { return clamp((t - from) / (to - from)) }

func smooth(p float64) float64 { return p * p * (3 - 2*p) }

func easeOut(p float64) float64 { return 1 - (1-p)*(1-p)*(1-p) }

// bump rises over [from, peak] and falls over [peak, to].
func bump(t, from, peak, to float64) float64 {
	if t < peak {
		return smooth(progress(t, from, peak))
	}
	return 1 - smooth(progress(t, peak, to))
}
