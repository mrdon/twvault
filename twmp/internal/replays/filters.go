package replays

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"
	"time"

	"github.com/mrdon/twvault/internal/clip"
)

// A clip's maker picks export filters when saving it, as when posting a
// picture: they restyle the GIF only (the replay viewer always shows the
// call as played), are stored with the clip, and nobody watching can
// change them. The filters themselves are twvault's (clip.Filters); this
// is the picker's side: its form, and the cap on how long they may make
// the GIF.

// MaxExport is the longest a filtered GIF may run. A slow modem makes a
// clip much longer (2400 baud about four times), and a GIF that long is
// too big to share; past this the picker says so and saving refuses.
const MaxExport = 2 * time.Minute

// ErrTooLong is a clip whose filters would make its GIF run past MaxExport.
var ErrTooLong = errors.New("clip runs too long with its filters")

// ErrFilters is a filter value the picker doesn't offer.
var ErrFilters = errors.New("bad clip filters")

// FilterForm is the picker's fields as posted: Speed "" (as played) or a
// baud rate, Timelapse "" or a factor, Cut and CRT "1" for on, and Screen
// "colour" (or "") or a phosphor.
type FilterForm struct {
	Speed, Timelapse, Cut, Screen, CRT string
}

// Filters checks the form's values against what the picker offers.
func (f FilterForm) Filters() (clip.Filters, error) {
	var out clip.Filters
	var err error
	if out.Baud, err = pick(f.Speed, clip.Bauds); err != nil {
		return clip.Filters{}, err
	}
	if out.Timelapse, err = pick(f.Timelapse, clip.Timelapses); err != nil {
		return clip.Filters{}, err
	}
	if out.CutDeadTime, err = on(f.Cut); err != nil {
		return clip.Filters{}, err
	}
	if out.CRT, err = on(f.CRT); err != nil {
		return clip.Filters{}, err
	}
	switch {
	case f.Screen == "" || f.Screen == "colour":
	case slices.Contains(clip.Phosphors, f.Screen):
		out.Phosphor = f.Screen
	default:
		return clip.Filters{}, fmt.Errorf("%w: screen %q", ErrFilters, f.Screen)
	}
	return out, nil
}

func pick(v string, allowed []int) (int, error) {
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || !slices.Contains(allowed, n) {
		return 0, fmt.Errorf("%w: %q", ErrFilters, v)
	}
	return n, nil
}

func on(v string) (bool, error) {
	switch v {
	case "":
		return false, nil
	case "1":
		return true, nil
	}
	return false, fmt.Errorf("%w: %q", ErrFilters, v)
}

// clipOptions renders [startMS, endMS] of a turn with f.
func clipOptions(startMS, endMS int64, f clip.Filters) clip.Options {
	return clip.Options{From: ms(startMS), To: ms(endMS), Filters: f}
}

// Preview is how a clip of rec over [startMS, endMS] with f would look
// (the screen at its end, filters applied) and how long its GIF would
// run, without making the GIF.
func (s *Service) Preview(ctx context.Context, rec *Recording, startMS, endMS int64, f clip.Filters) (image.Image, time.Duration, error) {
	c, err := s.draw(ctx, rec, clipOptions(startMS, endMS, f))
	if err != nil {
		return nil, 0, err
	}
	return c.Still(), c.Length(), nil
}

// ExportLength is how long a clip's GIF would run, ErrTooLong past
// MaxExport.
func (s *Service) ExportLength(ctx context.Context, rec *Recording, startMS, endMS int64, f clip.Filters) (time.Duration, error) {
	_, n, err := s.Preview(ctx, rec, startMS, endMS, f)
	if err == nil && n > MaxExport {
		err = fmt.Errorf("%w: %v", ErrTooLong, n.Round(time.Second))
	}
	return n, err
}

// draw runs rec's screen output through a clip with opt.
func (s *Service) draw(ctx context.Context, rec *Recording, opt clip.Options) (*clip.Clip, error) {
	screen, err := s.Screen(ctx, rec)
	if err != nil {
		return nil, err
	}
	screen, to := pace(screen, opt.From.Milliseconds(), opt.To.Milliseconds())
	opt.To = ms(to)
	c := clip.New(opt)
	for _, ch := range screen {
		c.Write(ms(ch.At), ch.Data)
	}
	return c, nil
}
