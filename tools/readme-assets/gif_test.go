package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"
)

func filled(c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestEncodeGIF(t *testing.T) {
	white, red := filled(color.White), filled(color.RGBA{R: 255, A: 255})
	red.Set(0, 0, color.White)
	var out bytes.Buffer
	frames := []frame{{white, 300 * time.Millisecond}, {white, 200 * time.Millisecond}, {red, time.Second}}
	if err := encodeGIF(&out, frames); err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 2 || g.Config.Width != 4 || g.Config.Height != 4 {
		t.Fatalf("decoded %d frames at %dx%d, want the repeated frame merged: 2 frames at 4x4", len(g.Image), g.Config.Width, g.Config.Height)
	}
	if g.Delay[0] != 50 || g.Delay[1] != 100 {
		t.Fatalf("delays = %v, want [50 100]", g.Delay)
	}
	if b := g.Image[1].Bounds(); b != image.Rect(0, 0, 4, 4) {
		t.Fatalf("second frame covers %v, want the changed area", b)
	}
	if got := g.Image[1].At(1, 1); !sameColor(got, color.RGBA{R: 255, A: 255}) {
		t.Fatalf("pixel (1,1) = %v, want red", got)
	}
	if _, _, _, a := g.Image[1].At(0, 0).RGBA(); a != 0 {
		t.Fatal("an unchanged pixel inside the changed area should be transparent")
	}
}

func sameColor(a, b color.Color) bool {
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}
