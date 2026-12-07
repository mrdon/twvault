package web

import (
	"fmt"
	"net/http"
	"time"

	"github.com/mrdon/twvault/twmp/internal/activity"
)

// /admin/activity: who played when (internal/activity), with small bar
// charts drawn here as SVG rects: sizes are attributes, colours classes,
// so nothing needs inline style or a script.

// bar is one rect of a chart, in its viewBox's units.
type bar struct {
	X, Y, W, H float64
	Title      string
}

type chart struct {
	W, H   float64
	Bars   []bar // the main series
	Inner  []bar // a second series drawn inside the first, or nil
	Labels []bar // x-axis labels: X, Title, and W 0 for the first
	Max    int
}

// chartH is a chart's height in its viewBox; the width is the caller's,
// narrower for a half-width panel so its labels read the same size.
const chartH = 120.0

// barChart draws values as columns; inner (optional, same length) as
// narrower columns inside them. labelEvery puts a label under every nth.
func barChart(chartW float64, values, inner []int, titles, labels []string, labelEvery int) chart {
	c := chart{W: chartW, H: chartH + 16, Max: 1}
	for _, v := range values {
		c.Max = max(c.Max, v)
	}
	step := chartW / float64(max(len(values), 1))
	h := func(v int) float64 { return chartH * float64(v) / float64(c.Max) }
	for i, v := range values {
		x := float64(i) * step
		c.Bars = append(c.Bars, bar{X: x + 1, Y: chartH - h(v), W: step - 2, H: h(v), Title: titles[i]})
		if inner != nil {
			c.Inner = append(c.Inner, bar{X: x + step/4, Y: chartH - h(inner[i]), W: step / 2, H: h(inner[i]), Title: titles[i]})
		}
		if labelEvery > 0 && i%labelEvery == 0 {
			// The first label starts at its bar, so it isn't cut at the edge.
			lx := x + step/2
			if i == 0 {
				lx = x
			}
			c.Labels = append(c.Labels, bar{X: lx, Y: chartH + 13, W: float64(i), Title: labels[i]})
		}
	}
	return c
}

type helperShare struct {
	activity.Share
	Label string
	Pct   int
	W     float64 // of 100
}

func helperLabel(h string) string {
	switch h {
	case "none":
		return "No helper"
	case "kelvin":
		return "Kelvin Helper"
	case "twhelp":
		return "Trade Wars Helper"
	case "":
		return "Not recorded (older calls)"
	}
	return h
}

func (s *Server) adminActivity(w http.ResponseWriter, r *http.Request) {
	rep, err := activity.Read(r.Context(), s.auth.Pool)
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	var calls, players []int
	var titles, labels []string
	for _, d := range rep.Days {
		calls, players = append(calls, d.Calls), append(players, d.Players)
		titles = append(titles, fmt.Sprintf("%s: %d calls, %d players", d.Date.Format("Mon Jan 2"), d.Calls, d.Players))
		labels = append(labels, d.Date.Format("Jan 2"))
	}
	daily := barChart(600, calls, players, titles, labels, 5)
	var signups []int
	titles, labels = nil, nil
	for _, wk := range rep.Signups {
		signups = append(signups, wk.Users)
		titles = append(titles, fmt.Sprintf("Week of %s: %d new", wk.Start.Format("Jan 2"), wk.Users))
		labels = append(labels, wk.Start.Format("Jan 2"))
	}
	weekly := barChart(300, signups, nil, titles, labels, 2)
	shares := make([]helperShare, len(rep.Helpers))
	for i, h := range rep.Helpers {
		shares[i] = helperShare{Share: h, Label: helperLabel(h.Helper)}
		if rep.Calls > 0 {
			shares[i].Pct = (100*h.Calls + rep.Calls/2) / rep.Calls
			shares[i].W = 100 * float64(h.Calls) / float64(rep.Calls)
		}
	}
	s.render(w, r, http.StatusOK, "admin_activity", page{Title: "Activity", Nav: "activity",
		Data: map[string]any{"R": rep, "Daily": daily, "Weekly": weekly, "Shares": shares, "Days": activity.Days}})
}

// span is a duration as players read it: "1h 05m", "12m", "40s".
func span(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d <= 0:
		return "-"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
}
