// Package clip renders part of a game session as an animated GIF, the
// way the player's VGA screen showed it: the session's output is drawn
// on the screen model (internal/screen) and each change becomes a frame,
// in the IBM VGA font and the 16-colour palette. It is for sharing a
// moment outside twvault (docs/replay.md, "Clips").
//
// Feed it the output with each write's time (game.ReplayOptions.Output
// gives a replay's), then Encode. Output before From only builds up the
// screen, so the clip opens on what the player was looking at.
//
// Clips stay small: the image is 720x400 (80x25 cells of 9x16), only the
// changed rectangle of the screen is stored per frame, writes close
// together share a frame, and long pauses are shortened.
//
// Filters (filter.go) restyle a clip for export: modem speeds, a
// timelapse and cutting dead time change its timeline (timeline.go); a
// monochrome phosphor and CRT scanlines change each frame (look.go).
package clip

import (
	"errors"
	"image"
	"image/color"
	"image/gif"
	"io"
	"time"

	"github.com/mrdon/twvault/internal/screen"
)

// Defaults for Options' zero values.
const (
	DefaultMaxIdle  = 1500 * time.Millisecond
	DefaultMinFrame = 100 * time.Millisecond
	DefaultHold     = 3 * time.Second
)

// Options choose the part of the session and its pacing.
type Options struct {
	// From and To bound the clip, as times from the session's start;
	// To 0 runs to the end.
	From, To time.Duration
	// MaxIdle caps how long one frame shows: a player thinking for a
	// minute becomes a short pause.
	MaxIdle time.Duration
	// MinFrame joins writes closer together than this into one frame.
	MinFrame time.Duration
	// Hold is how long the last frame shows before the GIF loops.
	Hold time.Duration
	// Filters restyle the clip; none is the session as played.
	Filters Filters
}

func (o Options) withDefaults() Options {
	if o.MaxIdle <= 0 {
		o.MaxIdle = DefaultMaxIdle
	}
	if o.MinFrame <= 0 {
		o.MinFrame = DefaultMinFrame
	}
	if o.Hold <= 0 {
		o.Hold = DefaultHold
	}
	return o
}

// Palette is the VGA text-mode palette, by VGA colour number.
var Palette = color.Palette{
	rgb(0x00, 0x00, 0x00), rgb(0x00, 0x00, 0xAA), rgb(0x00, 0xAA, 0x00), rgb(0x00, 0xAA, 0xAA),
	rgb(0xAA, 0x00, 0x00), rgb(0xAA, 0x00, 0xAA), rgb(0xAA, 0x55, 0x00), rgb(0xAA, 0xAA, 0xAA),
	rgb(0x55, 0x55, 0x55), rgb(0x55, 0x55, 0xFF), rgb(0x55, 0xFF, 0x55), rgb(0x55, 0xFF, 0xFF),
	rgb(0xFF, 0x55, 0x55), rgb(0xFF, 0x55, 0xFF), rgb(0xFF, 0xFF, 0x55), rgb(0xFF, 0xFF, 0xFF),
}

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 0xFF} }

// cell is what a screen cell shows.
type cell struct {
	r    rune
	attr uint8
}

// Clip collects a session's output and renders the frames.
type Clip struct {
	opt   Options
	tl    *timeline
	pal   color.Palette
	scr   *screen.Screen
	w, h  int           // in cells
	shown []cell        // the cells as the last frame left them
	dirty bool          // output since the last frame
	at    time.Duration // when the pending output began, on the clip's clock
	ended bool          // output past To arrived
	anim  gif.GIF
	times []time.Duration // each frame's time, on the clip's clock
}

// New starts a clip of an 80x25 screen.
func New(opt Options) *Clip {
	opt = opt.withDefaults()
	c := &Clip{opt: opt, tl: newTimeline(opt), pal: palette(opt.Filters),
		scr: screen.New(screen.Width, screen.Height), w: screen.Width, h: screen.Height}
	c.anim.Config = image.Config{ColorModel: c.pal, Width: c.w * cellW, Height: c.h * cellH}
	return c
}

// Write adds output the program wrote at time at (from the session's
// start). Times must not go backwards.
func (c *Clip) Write(at time.Duration, p []byte) {
	if c.ended {
		return
	}
	if c.opt.To > 0 && at > c.opt.To {
		c.flush()
		c.ended = true
		return
	}
	if at < c.opt.From {
		c.scr.Write(p) // the screen the clip opens on: not paced
		return
	}
	if c.shown == nil {
		c.frame(0) // the screen as the clip opens
	}
	c.tl.place(at, p, c.put)
}

// put draws output at time at on the clip's clock.
func (c *Clip) put(at time.Duration, p []byte) {
	if c.dirty && at-c.at >= c.opt.MinFrame {
		c.flush()
	}
	if !c.dirty {
		c.dirty, c.at = true, at
	}
	c.scr.Write(p)
}

// flush makes a frame of output still pending.
func (c *Clip) flush() {
	if c.dirty {
		c.frame(c.at)
		c.dirty = false
	}
}

// Frames is how many frames the clip has so far.
func (c *Clip) Frames() int { return len(c.anim.Image) }

// Length is how long the clip runs so far, the last frame's hold
// included: its filters' timeline, without making the GIF. The GIF's
// frames come to at most this, and less only by joining writes less
// than MinFrame apart.
func (c *Clip) Length() time.Duration { return c.tl.end + c.opt.Hold }

// frame adds the screen as it is now as a frame at time at: the
// rectangle of cells that changed since the last frame, or the whole
// screen for the first.
func (c *Clip) frame(at time.Duration) {
	now := make([]cell, c.w*c.h)
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			r, a := c.scr.Cell(x, y)
			now[y*c.w+x] = cell{r, a}
		}
	}
	x0, y0, x1, y1 := 0, 0, c.w, c.h
	if c.shown != nil {
		x0, y0, x1, y1 = c.w, c.h, -1, -1
		for i := range now {
			if now[i] != c.shown[i] {
				x, y := i%c.w, i/c.w
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
		}
		if x1 < 0 {
			return // nothing visible changed: the last frame just shows longer
		}
	}
	c.shown = now
	img := image.NewPaletted(image.Rect(x0*cellW, y0*cellH, x1*cellW, y1*cellH), c.pal)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c.draw(img, x, y, now[y*c.w+x])
		}
	}
	c.anim.Image = append(c.anim.Image, img)
	c.anim.Disposal = append(c.anim.Disposal, gif.DisposalNone)
	c.times = append(c.times, at)
}

// draw renders one cell into img.
func (c *Clip) draw(img *image.Paletted, x, y int, ce cell) {
	ch, ok := cp437[ce.r]
	if !ok {
		ch = '?'
	}
	for gy := 0; gy < cellH; gy++ {
		fg, bg := ce.attr&0x0F, ce.attr>>4
		if c.opt.Filters.CRT && gy%2 == 1 {
			fg, bg = fg+scanline, bg+scanline
		}
		row := glyphRow(ch, gy)
		off := img.PixOffset(x*cellW, y*cellH+gy)
		for gx := 0; gx < cellW; gx++ {
			if row&(1<<(cellW-1-gx)) != 0 {
				img.Pix[off+gx] = fg
			} else {
				img.Pix[off+gx] = bg
			}
		}
	}
}

// Encode finishes the clip and writes it as a looping GIF. A clip whose
// range held no output is the screen as it was at From.
func (c *Clip) Encode(w io.Writer) error {
	if c.shown == nil {
		c.frame(0)
	}
	c.flush()
	if len(c.anim.Image) == 0 {
		return errors.New("clip: nothing to show")
	}
	c.anim.Delay = make([]int, len(c.times))
	for i := range c.times {
		d := c.opt.Hold
		if i+1 < len(c.times) {
			d = min(c.times[i+1]-c.times[i], c.opt.MaxIdle)
		}
		c.anim.Delay[i] = max(2, int(d/(10*time.Millisecond))) // browsers treat <2 as slow
	}
	return gif.EncodeAll(w, &c.anim)
}
