package main

import (
	"image"
	"image/color"
	"testing"
)

func TestParseDA1(t *testing.T) {
	for _, c := range []struct {
		in          string
		sixel, done bool
	}{
		{"\x1b[?62;4;22c", true, true},
		{"\x1b[?62;22c", false, true},
		{"\x1b[?62;4", false, false},
	} {
		if s, d := parseDA1([]byte(c.in)); s != c.sixel || d != c.done {
			t.Errorf("parseDA1(%q) = %v,%v", c.in, s, d)
		}
	}
}

func TestCircleAvatar(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for i := range src.Pix {
		src.Pix[i] = 200
	}
	got := circle(src, 60, nil)
	if got.Bounds().Dx() != 60 || got.Bounds().Dy() != 60 {
		t.Fatalf("size %v", got.Bounds())
	}
	if a := got.NRGBAAt(0, 0).A; a != 0 {
		t.Fatalf("corner should be transparent, alpha %d", a)
	}
	if a := got.NRGBAAt(30, 30).A; a == 0 {
		t.Fatal("centre should be opaque")
	}
	bg := color.NRGBA{1, 2, 3, 255}
	if c := circle(src, 60, bg).NRGBAAt(0, 0); c != bg {
		t.Fatalf("corner should take the background, got %v", c)
	}
}
