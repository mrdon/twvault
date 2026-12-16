package replays

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// A game's best moments, for its page once it is over
// (docs/victories.md, "After the end"): the clips players saved first,
// then the tagger's biggest moments. Highlights stay private unless
// their player publishes them, the end of the game included: a viewer
// sees only published ones and their own (Visible), as in the feed.

// bestRank orders the tagger's kinds, most dramatic first; kinds not
// listed (mines, busted, escape, attack) are never picked.
var bestRank = map[string]int{
	KindKill:    1,
	KindClaim:   2,
	KindPort:    3,
	KindDeath:   4,
	KindAmbush:  5,
	KindFed:     5,
	KindPlanet:  6, // a trader's first only
	KindReward:  7,
	KindRobbery: 7,
	KindTheft:   7,
	KindTrade:   8, // the game's single biggest only
	KindRank:    9,
}

// bestEach caps the moments picked of one kind, and on one game day.
const bestEach = 2

// Visible are the highlights of a game viewerID may watch: every
// published one, and their own ("" signed out: published only), oldest
// first.
func Visible(ctx context.Context, db *pgxpool.Pool, universeID, viewerID string, limit int) ([]*Highlight, error) {
	rows, err := db.Query(ctx, `SELECT `+hlCols+hlFrom+`WHERE h.universe_id = $1
		AND (h.published_at IS NOT NULL OR h.user_id::text = $2)
		ORDER BY h.created_at, h.at_ms, h.id LIMIT $3`, universeID, viewerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Highlight
	for rows.Next() {
		h, err := scanHL(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// Best picks at most n of hs: their clips first, by when they happened,
// then the biggest tagged moments by bestRank, at most bestEach of a kind
// or of a game day (dayOf), shown in game order. hs are the highlights
// the viewer may watch (Visible).
func Best(hs []*Highlight, dayOf func(time.Time) int, n int) []*Highlight {
	var clips, auto []*Highlight
	firstPlanet := map[string]bool{} // user IDs
	var trade *Highlight
	for _, h := range hs {
		switch _, ok := bestRank[h.Kind]; {
		case h.Kind == KindClip:
			clips = append(clips, h)
		case !ok:
		case h.Kind == KindPlanet:
			if !firstPlanet[h.UserID] {
				firstPlanet[h.UserID] = true
				auto = append(auto, h)
			}
		case h.Kind == KindTrade:
			if trade == nil || tradeCredits(h.Text) > tradeCredits(trade.Text) {
				trade = h
			}
		default:
			auto = append(auto, h)
		}
	}
	if trade != nil {
		auto = append(auto, trade)
	}
	byTime := func(a, b *Highlight) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.AtMS, b.AtMS), strings.Compare(a.ID, b.ID))
	}
	slices.SortStableFunc(clips, byTime)
	out := clips[:min(len(clips), n)]
	perDay := map[int]int{}
	for _, h := range out {
		perDay[dayOf(h.CreatedAt)]++
	}
	slices.SortStableFunc(auto, func(a, b *Highlight) int {
		return cmp.Or(cmp.Compare(bestRank[a.Kind], bestRank[b.Kind]), byTime(a, b))
	})
	perKind := map[string]int{}
	var picked []*Highlight
	for _, h := range auto {
		if len(out)+len(picked) >= n {
			break
		}
		d := dayOf(h.CreatedAt)
		if perKind[h.Kind] >= bestEach || d > 0 && perDay[d] >= bestEach {
			continue
		}
		perKind[h.Kind]++
		perDay[d]++
		picked = append(picked, h)
	}
	slices.SortStableFunc(picked, byTime)
	return append(slices.Clip(out), picked...)
}

var creditsRE = regexp.MustCompile(`for ([0-9,]+) credits`)

// tradeCredits is the credits a trade highlight tells of (tag.go's
// "Sold 250 holds of Equipment for 61,250 credits"), 0 if none.
func tradeCredits(text string) int64 {
	m := creditsRE.FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	return n
}
