package clip

import (
	"image"
	"image/color"
	"math"
)

// The visual filters only change the palette and which entry a pixel
// takes, so a frame still stores just the cells that changed and a
// filtered GIF stays about as small as a plain one.
//
// CRT is scanlines only, at the clip's own 720x400: every other row of
// pixels takes a dimmed copy of its colour (16 more palette entries).
// A barrel warp was tried and left out. Nearest-neighbour warping makes
// straight text edges jagged; smoothing it needs blended colours a
// 256-colour palette can't hold without dithering, and either way every
// pixel of a changed area shifts, so frames compress far worse (a plain
// warp made the test session's GIF four times the size).

// scanline is how far a pixel's palette entry moves for the dim rows.
const scanline = 16

// scanDim is how bright a scanline row is.
const scanDim = 0.55

// phosphors are the monitors' colours at full brightness: P3 amber and
// P1 green.
var phosphors = map[string]color.RGBA{
	"amber": {0xFF, 0xB0, 0x00, 0xFF},
	"green": {0x33, 0xFF, 0x33, 0xFF},
}

// palette is the clip's palette for f: VGA colour, or one phosphor's
// shades, then the dimmed scanline copies with CRT.
func palette(f Filters) color.Palette {
	pal := append(color.Palette{}, Palette...)
	if tint, ok := phosphors[f.Phosphor]; ok {
		for i, c := range Palette {
			pal[i] = shade(tint, mono(c.(color.RGBA)))
		}
	}
	if f.CRT {
		for _, c := range pal[:16] {
			pal = append(pal, shade(c.(color.RGBA), scanDim))
		}
	}
	return pal
}

// mono is how bright a monochrome monitor draws colour c, 0 to 1. A
// mono monitor showed colours by their brightness; the square root lifts
// dark ones (blue is nearly black by luminance) so text stays readable.
func mono(c color.RGBA) float64 {
	y := (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)) / 255
	return math.Sqrt(y)
}

func shade(c color.RGBA, k float64) color.RGBA {
	m := func(v uint8) uint8 { return uint8(math.Round(float64(v) * k)) }
	return color.RGBA{m(c.R), m(c.G), m(c.B), 0xFF}
}

// Still is the screen as the clip has it now, filters applied: a
// preview of how the GIF looks.
func (c *Clip) Still() *image.Paletted {
	img := image.NewPaletted(image.Rect(0, 0, c.w*cellW, c.h*cellH), c.pal)
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			r, a := c.scr.Cell(x, y)
			c.draw(img, x, y, cell{r, a})
		}
	}
	return img
}
