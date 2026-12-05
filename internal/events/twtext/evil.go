package twtext

import "regexp"

// Notices of the evil path: dumping cargo (colonists cost alignment)
// and blowing up a planet (a planet bust gains experience). Kept apart
// from noticeRules' table so the evil path's additions stay together.
func init() {
	noticeRules = append(noticeRules,
		// seen: "20 holds of Colonists jettisoned into deep space.", then
		// "For killing these Colonists, your alignment went down by 20
		// point(s)." Only the day's first jettison prints it.
		struct {
			kind string
			re   *regexp.Regexp
			more *regexp.Regexp
		}{kind: "jettisoned", re: regexp.MustCompile(`^(?P<count>[\d,]+) holds of (?P<product>.+?) jettisoned into deep space`)},
		// seen, after the detonation's art and a pause: "For blowing up
		// this planet you receive 50 experience point(s)."
		struct {
			kind string
			re   *regexp.Regexp
			more *regexp.Regexp
		}{kind: "planet_destroyed", re: regexp.MustCompile(`^For blowing up this planet`)},
	)
}
