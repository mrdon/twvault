package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

const bridgeLogUsage = `usage: twmp bridge-log [flags]

Prints a Bridge voice session from the debug log (make -C twmp serve-debug)
as a timeline, one turn per utterance:

  HH:MM:SS  SAID "…" (mode) → KIND run=… keys=… say="…" · why
            PLAN: the plan Bridge had when it heard this (when it changed)
            SCRIPT: what the script writer said it wrote
            RAN: what the page sent the helper
            RESULT: the helper's note (kind)
            ANSWER: "question" → answer
            CLIENT: browser events not covered above
            ERR: warnings and errors

Flags:`

// bridgeLogCommand prints a Bridge session from the debug log.
func bridgeLogCommand(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("bridge-log", flag.ContinueOnError)
	fl.SetOutput(out)
	fl.Usage = func() { fmt.Fprintln(out, bridgeLogUsage); fl.PrintDefaults() }
	file := fl.String("file", defaultDebugLog(), "debug log to read")
	since := fl.String("since", "", "only from this long ago (30m, 2h) or this local time (HH:MM, of the log's last day)")
	last := fl.Int("last", 0, "only the last N turns")
	user := fl.String("user", "", "only this user id (a prefix will do)")
	grep := fl.String("grep", "", "only turns mentioning this text (case-insensitive)")
	var o timelineOpts
	fl.BoolVar(&o.full, "full", false, "don't truncate long fields")
	fl.BoolVar(&o.source, "source", false, "include each script's source")
	fl.BoolVar(&o.verbose, "verbose", false, "include every browser event (mode changes, hear requests...)")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	f, err := os.Open(*file)
	if err != nil {
		return fmt.Errorf("opening debug log: %w", err)
	}
	defer f.Close()
	recs, err := readSlog(f)
	if err != nil {
		return fmt.Errorf("reading %s: %w", *file, err)
	}
	if recs, err = filterRecords(recs, *since, *user, time.Now()); err != nil {
		return err
	}
	turns := selectTurns(buildTurns(recs, o), *grep, *last)
	for _, t := range turns {
		if t.Head != "" {
			fmt.Fprintln(out, t.Head)
		}
		for _, l := range t.Lines {
			fmt.Fprintln(out, l)
		}
	}
	if len(turns) == 0 {
		fmt.Fprintln(out, "no Bridge turns in", *file, "for that window (was it run with make serve-debug?)")
	}
	return nil
}

// defaultDebugLog finds the log from the repository root or from twmp/.
func defaultDebugLog() string {
	for _, p := range []string{"twmp/twmp-data/debug.log", "twmp-data/debug.log"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "twmp/twmp-data/debug.log"
}

// filterRecords keeps records in the window and for the user. Records
// without a user (helper input and view, script written) stay in.
func filterRecords(recs []logRecord, since, user string, now time.Time) ([]logRecord, error) {
	from, err := sinceTime(since, recs, now)
	if err != nil {
		return nil, err
	}
	var out []logRecord
	for _, r := range recs {
		if r.Time.Before(from) {
			continue
		}
		if u := r.get("user"); user != "" && u != "" && !strings.HasPrefix(u, user) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// sinceTime reads --since: a duration back from now, or HH:MM on the
// day of the log's last record, in the log's zone.
func sinceTime(since string, recs []logRecord, now time.Time) (time.Time, error) {
	if since == "" {
		return time.Time{}, nil
	}
	if d, err := time.ParseDuration(since); err == nil {
		return now.Add(-d), nil
	}
	hm, err := time.Parse("15:04", since)
	if err != nil {
		return time.Time{}, fmt.Errorf("--since %q: want a duration (30m) or HH:MM", since)
	}
	ref := now
	if len(recs) > 0 {
		ref = recs[len(recs)-1].Time
	}
	at := time.Date(ref.Year(), ref.Month(), ref.Day(), hm.Hour(), hm.Minute(), 0, 0, ref.Location())
	if at.After(ref) {
		at = at.AddDate(0, 0, -1)
	}
	return at, nil
}

// selectTurns applies --grep and --last.
func selectTurns(turns []bridgeTurn, grep string, last int) []bridgeTurn {
	if grep != "" {
		g := strings.ToLower(grep)
		var kept []bridgeTurn
		for _, t := range turns {
			if strings.Contains(strings.ToLower(t.text()), g) {
				kept = append(kept, t)
			}
		}
		turns = kept
	}
	if last > 0 && len(turns) > last {
		turns = turns[len(turns)-last:]
	}
	return turns
}
