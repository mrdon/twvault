// Command twmp-presets builds twmp's game-edit presets from TWGS .twa
// archives, and reports how much of each archive 1.03d can carry over.
//
//	go run ./twmp/cmd/twmp-presets -twa DIR          # write twmp/internal/presets/presets.json
//	go run ./twmp/cmd/twmp-presets -twa DIR -survey  # table for every .twa in DIR
//
// DIR holds the archives as downloaded from classictw.com, named
// "<attachment id>_<file name>". sources.json (beside this file) picks the
// edits to offer and credits their authors. The archives are third-party
// files holding whole games, players included, so they stay out of the
// repository: only the mapped settings are written.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/presets"
)

type source struct {
	File   string `json:"file"`
	Key    string `json:"key"`
	Name   string `json:"name"`
	Author string `json:"author"`
	Year   int    `json:"year"`
	Topic  int    `json:"topic"`
	Blurb  string `json:"blurb"`
	// Fit maps the edit's ship names that are too long for 1.03d to
	// hand-picked shorter ones; others are shortened automatically.
	Fit map[string]string `json:"fit,omitempty"`
}

func main() {
	dir := flag.String("twa", "", "directory of .twa archives (required)")
	srcPath := flag.String("sources", "twmp/cmd/twmp-presets/sources.json", "curated list of edits")
	out := flag.String("out", "twmp/internal/presets/presets.json", "where to write the presets")
	survey := flag.Bool("survey", false, "print how every archive in -twa maps, instead of writing presets")
	flag.Parse()
	if *dir == "" {
		flag.Usage()
		os.Exit(2)
	}
	var err error
	if *survey {
		err = runSurvey(*dir)
	} else {
		err = build(*dir, *srcPath, *out)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "twmp-presets:", err)
		os.Exit(1)
	}
}

func load(path string, fit map[string]string) (presets.Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return presets.Result{}, err
	}
	defer f.Close()
	a, err := presets.ReadArchive(f)
	if err != nil {
		return presets.Result{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return presets.Map(a, fit), nil
}

func build(dir, srcPath, out string) error {
	b, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	var srcs []source
	if err := json.Unmarshal(b, &srcs); err != nil {
		return fmt.Errorf("%s: %w", srcPath, err)
	}
	var ps []presets.Preset
	for _, s := range srcs {
		r, err := load(filepath.Join(dir, s.File), s.Fit)
		if err != nil {
			return err
		}
		if err := r.Settings.Validate(); err != nil {
			return fmt.Errorf("%s: %w", s.File, err)
		}
		var stats *[ships.Classes]ships.ClassStats
		if r.StatsCarried {
			stats = &r.Stats
			for c, cs := range r.Stats {
				if err := cs.Check(); err != nil {
					return fmt.Errorf("%s: %s: %w", s.File, ships.StockNames[c], err)
				}
			}
		}
		exact, approx, dropped := r.Counts()
		ps = append(ps, presets.Preset{
			ShipStats: stats,
			Key:       s.Key, Name: s.Name, Author: s.Author, Year: s.Year, Topic: s.Topic, Blurb: s.Blurb,
			Settings: r.Settings, ShipNames: r.Renames, Highlights: highlights(r.Settings), Notes: r.Notes(),
			Dropped: r.DroppedSummary(),
			Kept:    fmt.Sprintf("%d of %d settings", exact+approx, exact+approx+dropped),
		})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(ps); err != nil {
		return err
	}
	return os.WriteFile(out, buf.Bytes(), 0o644)
}

// highlights are the values a veteran recognises an edit by.
func highlights(v settings.Values) []string {
	turns := fmt.Sprintf("%s turns a day", comma(v["turns_per_day"]))
	if v["turns_per_day"] == 9999 {
		turns = "9,999 turns a day (the most 1.03d allows)"
	}
	corp := fmt.Sprintf("Corps of up to %d", v["max_corp_members"])
	if v["max_corp_members"] == 0 {
		corp = "Corps of any size"
	}
	return []string{
		turns,
		fmt.Sprintf("Start with %s fighters, %s credits, %d holds",
			comma(v["initial_fighters"]), comma(v["initial_credits"]), v["initial_holds"]),
		corp,
	}
}

func comma(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// runSurvey prints, for each archive, how many settings map, and for each
// setting how often it maps across all archives.
func runSurvey(dir string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type tally struct{ exact, approx, dropped int }
	perField := map[string]*tally{}
	var sumKept, sumAll, files int
	fmt.Printf("%-40s %7s %5s %6s %7s %5s %5s %7s %s\n", "archive", "sectors", "exact", "approx", "dropped", "kept", "ships", "renamed", "stat notes")
	for _, e := range ents {
		if !strings.EqualFold(filepath.Ext(e.Name()), ".twa") {
			continue
		}
		r, err := load(filepath.Join(dir, e.Name()), nil)
		if err != nil {
			fmt.Printf("%-40s %v\n", e.Name(), err)
			continue
		}
		exact, approx, dropped := r.Counts()
		total := exact + approx + dropped
		files++
		sumKept += exact + approx
		sumAll += total
		fmt.Printf("%-40s %7d %5d %6d %7d %4.0f%% %5d %7d %d\n", trunc(e.Name(), 40), r.Sectors, exact, approx, dropped,
			100*float64(exact+approx)/float64(total), len(r.Ships), len(r.Renames), len(r.StatNotes))
		for _, f := range r.Fields {
			t := perField[f.From]
			if t == nil {
				t = &tally{}
				perField[f.From] = t
			}
			switch f.Kind {
			case presets.Exact:
				t.exact++
			case presets.Approx:
				t.approx++
			default:
				t.dropped++
			}
		}
	}
	fmt.Printf("\n%d archives: %d of %d settings kept (%.0f%%); every archive loses its universe, extra ships and planets\n\n",
		files, sumKept, sumAll, 100*float64(sumKept)/float64(sumAll))
	keys := make([]string, 0, len(perField))
	for k := range perField {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Printf("%-44s %5s %6s %7s\n", "setting", "exact", "approx", "dropped")
	for _, k := range keys {
		t := perField[k]
		fmt.Printf("%-44s %5d %6d %7d\n", k, t.exact, t.approx, t.dropped)
	}
	return nil
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
