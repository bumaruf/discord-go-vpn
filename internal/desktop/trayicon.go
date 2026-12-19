package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// EclipsePNG draws the Shade mark (a ring with its right half filled) in c on a
// transparent square of size pixels, for the tray. The geometry is the 24-unit
// viewBox of build/brand/shade-mark.svg, cropped to its 20-unit drawing.
func EclipsePNG(c color.Color, size int) []byte {
	const samples = 4
	r, g, b, _ := color.NRGBAModel.Convert(c).RGBA()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			hits := 0
			for sy := range samples {
				for sx := range samples {
					u := 2 + (float64(px)+(float64(sx)+0.5)/samples)/float64(size)*20
					v := 2 + (float64(py)+(float64(sy)+0.5)/samples)/float64(size)*20
					if inEclipse(u, v) {
						hits++
					}
				}
			}
			if hits > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(hits * 255 / (samples * samples))})
			}
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return out.Bytes()
}

// inEclipse reports whether (u, v) falls on the ring (radius 8, stroke 1.8) or
// on the crescent between the right half of the circle and a half ellipse
// (radii 4.5 by 8), both centred on (12, 12).
func inEclipse(u, v float64) bool {
	dx, dy := u-12, v-12
	d2 := dx*dx + dy*dy
	if d2 >= 7.1*7.1 && d2 <= 8.9*8.9 {
		return true
	}
	return dx >= 0 && d2 <= 64 && (dx*dx)/(4.5*4.5)+(dy*dy)/64 >= 1
}
