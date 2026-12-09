package clip

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Filters change an exported clip, as its maker chose them: some change
// its pacing (the timeline), the rest how each frame looks. A replay in a
// browser never uses them; they are for the GIF that leaves the site.
//
// Each filter is named at most once and is either on or has one value.
// As text (String, ParseFilters) they are comma-separated, in the order
// they apply, e.g. "cut_dead_time,baud=2400,phosphor=amber,crt".
type Filters struct {
	// CutDeadTime squeezes every pause to CutIdle, not MaxIdle.
	CutDeadTime bool
	// Baud is the modem speed text arrives at, in bits a second (ten bits
	// a character); 0 is as played. One of Bauds.
	Baud int
	// Timelapse plays the clip this many times faster; 0 is real time.
	// One of Timelapses.
	Timelapse int
	// Phosphor draws the clip on a one-colour monitor: "" is VGA colour.
	// One of Phosphors.
	Phosphor string
	// CRT dims alternate rows of pixels: a tube's scanlines.
	CRT bool
}

// The values a filter may take. Slow modems lengthen a clip a lot: 2400
// baud is about four times as long as play, so 1200 and 300 are left out.
var (
	Bauds      = []int{14400, 9600, 2400}
	Timelapses = []int{2, 4}
	Phosphors  = []string{"amber", "green"}
)

// Filter names, as the text form spells them.
const (
	FilterCutDeadTime = "cut_dead_time"
	FilterBaud        = "baud"
	FilterTimelapse   = "timelapse"
	FilterPhosphor    = "phosphor"
	FilterCRT         = "crt"
)

// String is the canonical text form: names in the order they apply, so
// equal Filters always give equal text (and GIFKeys).
func (f Filters) String() string {
	var parts []string
	if f.CutDeadTime {
		parts = append(parts, FilterCutDeadTime)
	}
	if f.Baud != 0 {
		parts = append(parts, FilterBaud+"="+strconv.Itoa(f.Baud))
	}
	if f.Timelapse != 0 {
		parts = append(parts, FilterTimelapse+"="+strconv.Itoa(f.Timelapse))
	}
	if f.Phosphor != "" {
		parts = append(parts, FilterPhosphor+"="+f.Phosphor)
	}
	if f.CRT {
		parts = append(parts, FilterCRT)
	}
	return strings.Join(parts, ",")
}

// ParseFilters reads the text form. Unknown names, repeats and values
// outside the allowed sets are errors; "" is no filters.
func ParseFilters(s string) (Filters, error) {
	var f Filters
	seen := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		if part == "" && s == "" {
			break
		}
		name, val, hasVal := strings.Cut(part, "=")
		if seen[name] {
			return Filters{}, fmt.Errorf("clip: filter %q given twice", name)
		}
		seen[name] = true
		var err error
		switch name {
		case FilterCutDeadTime, FilterCRT:
			if hasVal {
				return Filters{}, fmt.Errorf("clip: filter %q takes no value", name)
			}
			if name == FilterCRT {
				f.CRT = true
			} else {
				f.CutDeadTime = true
			}
		case FilterBaud:
			f.Baud, err = oneOf(name, val, Bauds)
		case FilterTimelapse:
			f.Timelapse, err = oneOf(name, val, Timelapses)
		case FilterPhosphor:
			if !slices.Contains(Phosphors, val) {
				err = fmt.Errorf("clip: phosphor %q isn't one of %v", val, Phosphors)
			}
			f.Phosphor = val
		default:
			err = fmt.Errorf("clip: no filter %q", name)
		}
		if err != nil {
			return Filters{}, err
		}
	}
	return f, nil
}

func oneOf(name, val string, allowed []int) (int, error) {
	n, err := strconv.Atoi(val)
	if err != nil || !slices.Contains(allowed, n) {
		return 0, fmt.Errorf("clip: %s %q isn't one of %v", name, val, allowed)
	}
	return n, nil
}

// RendererVersion changes whenever the same clip would render
// differently, so GIFs cached under GIFKey are made again.
//
// 2: filters; pauses are capped on the timeline, not per frame.
const RendererVersion = 2

// GIFKey names the GIF opt renders, for caching it: equal keys are the
// same GIF (from the same session output). It covers the range, the
// pacing, the filters and the renderer's version.
func (o Options) GIFKey() string {
	o = o.withDefaults()
	s := fmt.Sprintf("clip v%d from=%d to=%d idle=%d frame=%d hold=%d filters=%s", RendererVersion,
		o.From, o.To, o.MaxIdle, o.MinFrame, o.Hold, o.Filters)
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}
