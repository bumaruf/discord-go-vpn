package desktop

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

func TestEclipsePNGFillsTheRightCrescentAndLeavesTheLeftHollow(t *testing.T) {
	green := color.NRGBA{0x45, 0xd4, 0x83, 0xff}
	img, err := png.Decode(bytes.NewReader(EclipsePNG(green, 64)))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
		t.Fatalf("size = %v, want 64x64", b)
	}
	alpha := func(x, y int) uint32 { _, _, _, a := img.At(x, y).RGBA(); return a >> 8 }
	// viewBox unit u maps to pixel (u-2)*64/20.
	px := func(u float64) int { return int((u - 2) * 64 / 20) }
	if a := alpha(px(19), px(12)); a != 255 {
		t.Errorf("crescent alpha = %d, want 255", a)
	}
	if a := alpha(px(7), px(12)); a != 0 {
		t.Errorf("left inside alpha = %d, want 0 (hollow)", a)
	}
	if a := alpha(px(12), px(4)); a == 0 {
		t.Error("ring top is empty")
	}
	if a := alpha(0, 0); a != 0 {
		t.Errorf("corner alpha = %d, want 0", a)
	}
	r, g, b, _ := img.At(px(19), px(12)).RGBA()
	if uint8(r>>8) != 0x45 || uint8(g>>8) != 0xd4 || uint8(b>>8) != 0x83 {
		t.Errorf("colour = %02x%02x%02x, want 45d483", r>>8, g>>8, b>>8)
	}
}
