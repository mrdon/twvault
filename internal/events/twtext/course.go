package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	// "The shortest path from sector 1 to sector 500 is:" (1.03d, the
	// course plotter and the autopilot); 3.x puts "(6 hops, 18 turns)"
	// after "path".
	courseRe = regexp.MustCompile(`^The shortest path (?:\([^)]*\) )?from sector (\d+) to sector (\d+) is`)
	// "1 > 3 > 190 > 426": the path, maybe over several lines; 3.x
	// brackets unexplored sectors, "(426)".
	pathLineRe = regexp.MustCompile(`^[\d\s>()]+$`)
	pathNumRe  = regexp.MustCompile(`\d+`)
)

// ParseCourse returns the course plotted in text, or nil.
func ParseCourse(text string) *events.Course {
	ls := lines(text)
	for i, l := range ls {
		m := courseRe.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		c := &events.Course{}
		c.Source = events.SourceText
		c.From, _ = atoi(m[1])
		c.To, _ = atoi(m[2])
		for _, p := range ls[i+1:] {
			p = strings.TrimSpace(p)
			if p == "" && len(c.Path) == 0 {
				continue
			}
			if p == "" || !pathLineRe.MatchString(p) {
				break
			}
			for _, n := range pathNumRe.FindAllString(p, -1) {
				v, _ := atoi(n)
				c.Path = append(c.Path, v)
			}
		}
		if len(c.Path) < 2 || c.Path[0] != c.From || c.Path[len(c.Path)-1] != c.To {
			return nil // cut short: not a course to trust
		}
		return c
	}
	return nil
}
