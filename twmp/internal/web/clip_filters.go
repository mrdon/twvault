package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"strconv"
	"time"

	"github.com/mrdon/twvault/internal/clip"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/replays"
)

// The export filter picker under Save clip (replays/filters.go). The
// clip's maker previews a still of the clip's last screen with the
// filters and how long the GIF will run; saving stores the filters with
// the clip, and every GIF of it (download, share link) uses them.

// choice is one option of a picker row.
type choice struct{ Value, Label string }

// pickerRows are the picker's radio rows, by form field.
var (
	speedChoices = func() []choice {
		out := []choice{{"", "As played"}}
		for _, b := range clip.Bauds {
			l := strconv.Itoa(b)
			if b >= 10000 {
				l = strconv.FormatFloat(float64(b)/1000, 'f', -1, 64) + "k"
			}
			out = append(out, choice{strconv.Itoa(b), l})
		}
		return out
	}()
	timelapseChoices = func() []choice {
		out := []choice{{"", "Off"}}
		for _, n := range clip.Timelapses {
			out = append(out, choice{strconv.Itoa(n), strconv.Itoa(n) + "x"})
		}
		return out
	}()
	screenChoices = []choice{{"colour", "Colour"}, {"amber", "Amber"}, {"green", "Green"}}
)

type pickerData struct {
	Speeds, Timelapses, Screens []choice
	Length                      string // the GIF's running time with no filters
	MaxExport                   string
}

func picker(length time.Duration) pickerData {
	return pickerData{Speeds: speedChoices, Timelapses: timelapseChoices, Screens: screenChoices,
		Length: runTime(length), MaxExport: runTime(replays.MaxExport)}
}

// runTime is a GIF's running time as the picker shows it, m:ss.
func runTime(d time.Duration) string {
	s := int((d + time.Second/2) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// formFilters reads the picker's fields from r's form (posted or query).
func formFilters(r *http.Request) (clip.Filters, error) {
	return replays.FilterForm{Speed: r.FormValue("speed"), Timelapse: r.FormValue("timelapse"),
		Cut: r.FormValue("cut"), Screen: r.FormValue("screen"), CRT: r.FormValue("crt")}.Filters()
}

// previewArgs reads a preview's range and filters; false (and a 400) if
// they aren't usable.
func (s *Server) previewArgs(w http.ResponseWriter, r *http.Request, rec *replays.Recording) (int64, int64, clip.Filters, bool) {
	start, err1 := strconv.ParseInt(r.FormValue("start"), 10, 64)
	end, err2 := strconv.ParseInt(r.FormValue("end"), 10, 64)
	f, err := formFilters(r)
	if err1 != nil || err2 != nil || err != nil || replays.CheckRange(rec, start, end) != nil {
		http.Error(w, "Choose a clip and its filters.", http.StatusBadRequest)
		return 0, 0, f, false
	}
	return start, end, f, true
}

// clipLook is a still of the clip's last screen with the filters, PNG.
func (s *Server) clipLook(w http.ResponseWriter, r *http.Request) {
	_, rec := s.recording(w, r) // the player's own turns only
	if rec == nil {
		return
	}
	start, end, f, ok := s.previewArgs(w, r, rec)
	if !ok {
		return
	}
	img, _, err := s.replays.Preview(r.Context(), rec, start, end, f)
	if err != nil {
		log.Error("twmp: clip preview", "recording", rec.ID, "err", err)
		http.Error(w, "Couldn't preview the clip.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	png.Encode(w, img)
}

// clipLength is how long the clip's GIF would run with the filters:
// {"length": "m:ss", "ms": n, "too_long": bool}.
func (s *Server) clipLength(w http.ResponseWriter, r *http.Request) {
	_, rec := s.recording(w, r)
	if rec == nil {
		return
	}
	start, end, f, ok := s.previewArgs(w, r, rec)
	if !ok {
		return
	}
	n, err := s.replays.ExportLength(r.Context(), rec, start, end, f)
	if err != nil && !errors.Is(err, replays.ErrTooLong) {
		log.Error("twmp: clip length", "recording", rec.ID, "err", err)
		http.Error(w, "Couldn't preview the clip.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"length": runTime(n), "ms": n.Milliseconds(), "too_long": err != nil})
}
