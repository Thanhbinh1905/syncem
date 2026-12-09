package main

import (
	"cmp"
	"image"
	"image/color"
	"image/gif"
	"io"
	"slices"
	"time"
)

type frame struct {
	img   *image.RGBA
	delay time.Duration
}

const transparent = 255

// encodeGIF writes frames as a looping GIF with one shared palette. A frame
// equal to the one before only lengthens it; any other frame stores just the
// rectangle that changed, with unchanged pixels left transparent.
func encodeGIF(w io.Writer, frames []frame) error {
	pal := buildPalette(frames)
	nearest := map[color.RGBA]uint8{}
	index := func(c color.RGBA) uint8 {
		if i, ok := nearest[c]; ok {
			return i
		}
		i := uint8(pal.Index(c))
		nearest[c] = i
		return i
	}
	bounds := frames[0].img.Bounds()
	out := &gif.GIF{Config: image.Config{ColorModel: pal, Width: bounds.Dx(), Height: bounds.Dy()}}
	var prev []uint8
	for _, f := range frames {
		cur := make([]uint8, bounds.Dx()*bounds.Dy())
		for y := range bounds.Dy() {
			for x := range bounds.Dx() {
				o := f.img.PixOffset(x, y)
				p := f.img.Pix[o : o+4 : o+4]
				cur[y*bounds.Dx()+x] = index(color.RGBA{p[0], p[1], p[2], 255})
			}
		}
		delay := centiseconds(f.delay)
		if prev != nil {
			changed := diffBounds(prev, cur, bounds.Dx())
			if changed.Empty() {
				out.Delay[len(out.Delay)-1] += delay
				continue
			}
			img := image.NewPaletted(changed, pal)
			for y := changed.Min.Y; y < changed.Max.Y; y++ {
				for x := changed.Min.X; x < changed.Max.X; x++ {
					i := y*bounds.Dx() + x
					if cur[i] == prev[i] {
						img.SetColorIndex(x, y, transparent)
					} else {
						img.SetColorIndex(x, y, cur[i])
					}
				}
			}
			out.Image = append(out.Image, img)
		} else {
			img := image.NewPaletted(image.Rect(0, 0, bounds.Dx(), bounds.Dy()), pal)
			copy(img.Pix, cur)
			out.Image = append(out.Image, img)
		}
		out.Delay = append(out.Delay, delay)
		out.Disposal = append(out.Disposal, gif.DisposalNone)
		prev = cur
	}
	return gif.EncodeAll(w, out)
}

func centiseconds(d time.Duration) int {
	return max(2, int((d+5*time.Millisecond)/(10*time.Millisecond)))
}

func diffBounds(a, b []uint8, width int) image.Rectangle {
	r := image.Rectangle{}
	for i := range a {
		if a[i] != b[i] {
			r = r.Union(image.Rect(i%width, i/width, i%width+1, i/width+1))
		}
	}
	return r
}

// buildPalette picks the 255 most used colors after rounding each channel to
// 5 bits, so flat UI colors and the common text antialiasing shades stay
// exact. Index 255 is transparent.
func buildPalette(frames []frame) color.Palette {
	type bucket struct {
		n       int
		r, g, b int
		key     uint16
	}
	counts := map[uint16]*bucket{}
	for _, f := range frames {
		p := f.img.Pix
		for o := 0; o+3 < len(p); o += 4 {
			k := uint16(p[o]>>3)<<10 | uint16(p[o+1]>>3)<<5 | uint16(p[o+2]>>3)
			b := counts[k]
			if b == nil {
				b = &bucket{key: k}
				counts[k] = b
			}
			b.n++
			b.r += int(p[o])
			b.g += int(p[o+1])
			b.b += int(p[o+2])
		}
	}
	all := make([]*bucket, 0, len(counts))
	for _, b := range counts {
		all = append(all, b)
	}
	slices.SortFunc(all, func(a, b *bucket) int { return cmp.Or(b.n-a.n, int(a.key)-int(b.key)) })
	pal := make(color.Palette, 0, 256)
	for _, b := range all[:min(len(all), transparent)] {
		pal = append(pal, color.RGBA{uint8(b.r / b.n), uint8(b.g / b.n), uint8(b.b / b.n), 255})
	}
	for len(pal) < transparent {
		pal = append(pal, color.RGBA{A: 255})
	}
	return append(pal, color.RGBA{})
}
