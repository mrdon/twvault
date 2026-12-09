package guides

import (
	"math"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Full-text search over the guides' sections, BM25-ranked: an index
// built once (Default, over All), then Search and Section lookups.
// Small enough (about 600 KB of text) to keep in memory.

// BM25's usual constants; titleWeight counts a title's words that many
// times, so a section named for the query ranks over a passing mention.
const (
	bm25K1      = 1.2
	bm25B       = 0.75
	titleWeight = 3
	snippetLen  = 32 // words
)

// Hit is a section matching a query.
type Hit struct {
	Guide      string // the guide's ID
	GuideTitle string
	Section    string // the section's ID
	Title      string
	Snippet    string // the words around the best match, on one line
	URL        string
	Score      float64
}

// Index is a search index of guide sections.
type Index struct {
	secs   []Section
	titles map[string]string // guide ID to title
	post   map[string][]posting
	lens   []float64
	avg    float64
}

type posting struct {
	sec int
	tf  float64
}

// NewIndex splits and indexes the guides.
func NewIndex(gs []Guide) (*Index, error) {
	ix := &Index{titles: map[string]string{}, post: map[string][]posting{}}
	for _, g := range gs {
		ix.titles[g.ID] = g.Title
		secs, err := g.Sections()
		if err != nil {
			return nil, err
		}
		ix.secs = append(ix.secs, secs...)
	}
	total := 0.0
	for i, s := range ix.secs {
		tf := map[string]float64{}
		n := 0.0
		for _, t := range terms(s.Text) {
			tf[t]++
			n++
		}
		for _, t := range terms(s.Title) {
			tf[t] += titleWeight
			n += titleWeight
		}
		for t, c := range tf {
			ix.post[t] = append(ix.post[t], posting{i, c})
		}
		ix.lens = append(ix.lens, n)
		total += n
	}
	if len(ix.secs) > 0 {
		ix.avg = total / float64(len(ix.secs))
	}
	return ix, nil
}

var (
	defaultOnce sync.Once
	defaultIx   *Index
	defaultErr  error
)

// Default is the index of All, built on first use.
func Default() (*Index, error) {
	defaultOnce.Do(func() { defaultIx, defaultErr = NewIndex(All) })
	return defaultIx, defaultErr
}

// Sections is every section indexed, in guide and file order.
func (ix *Index) Sections() []Section { return ix.secs }

// Section is one guide's section by ID.
func (ix *Index) Section(guide, id string) (Section, bool) {
	for _, s := range ix.secs {
		if s.Guide == guide && s.ID == id {
			return s, true
		}
	}
	return Section{}, false
}

// GuideTitle is a guide's title, "" for none indexed.
func (ix *Index) GuideTitle(guide string) string { return ix.titles[guide] }

// Search is the k sections best matching query, best first; none for a
// query with no words the guides use.
func (ix *Index) Search(query string, k int) []Hit {
	q := unique(terms(query))
	score := map[int]float64{}
	n := float64(len(ix.secs))
	for _, t := range q {
		ps := ix.post[t]
		if len(ps) == 0 {
			continue
		}
		idf := math.Log(1 + (n-float64(len(ps))+0.5)/(float64(len(ps))+0.5))
		for _, p := range ps {
			norm := bm25K1 * (1 - bm25B + bm25B*ix.lens[p.sec]/ix.avg)
			score[p.sec] += idf * p.tf * (bm25K1 + 1) / (p.tf + norm)
		}
	}
	order := make([]int, 0, len(score))
	for i := range score {
		order = append(order, i)
	}
	sort.Slice(order, func(a, b int) bool {
		if score[order[a]] != score[order[b]] {
			return score[order[a]] > score[order[b]]
		}
		return order[a] < order[b]
	})
	if len(order) > k {
		order = order[:k]
	}
	hits := make([]Hit, 0, len(order))
	for _, i := range order {
		s := ix.secs[i]
		hits = append(hits, Hit{Guide: s.Guide, GuideTitle: ix.titles[s.Guide], Section: s.ID, Title: s.Title,
			Snippet: snippet(s.Text, q), URL: s.URL(), Score: score[i]})
	}
	return hits
}

// word is a word of a text and where it is.
type word struct {
	term       string
	start, end int
}

// words splits text into words: runs of letters and digits.
func words(text string) []word {
	var out []word
	start := -1
	for i, r := range text {
		in := unicode.IsLetter(r) || unicode.IsDigit(r)
		switch {
		case in && start < 0:
			start = i
		case !in && start >= 0:
			out = append(out, word{stem(strings.ToLower(text[start:i])), start, i})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, word{stem(strings.ToLower(text[start:])), start, len(text)})
	}
	return out
}

// terms are the text's words as the index keeps them: stemmed, without
// stop words.
func terms(text string) []string {
	var out []string
	for _, w := range words(text) {
		if !stop[w.term] {
			out = append(out, w.term)
		}
	}
	return out
}

func unique(ts []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range ts {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be but by can do does for from get got had has have he her his how i if in
		into is it its me my no not of on or our she so that the their them then there they this to too up was we were what
		when where which who why will with would you your`) {
		stop[stem(w)] = true
	}
}

// stem trims common English endings, the same for the index and a
// query, so "planets", "attacking" and "attacked" meet "planet" and
// "attack". Crude, but both sides agree.
func stem(w string) string {
	n := len(w)
	switch {
	case n > 4 && strings.HasSuffix(w, "ies"):
		return w[:n-3] + "y"
	case n > 5 && strings.HasSuffix(w, "ing"):
		return w[:n-3]
	case n > 4 && strings.HasSuffix(w, "ed"):
		return w[:n-2]
	case n > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		return w[:n-1]
	}
	return w
}

// snippet is the stretch of snippetLen words with the most of the
// query's terms, whitespace collapsed.
func snippet(text string, q []string) string {
	ws := words(text)
	if len(ws) == 0 {
		return ""
	}
	want := map[string]bool{}
	for _, t := range q {
		want[t] = true
	}
	best, bestAt := -1, 0
	for i := range ws {
		if !want[ws[i].term] {
			continue
		}
		seen := map[string]bool{}
		for j := i; j < len(ws) && j < i+snippetLen; j++ {
			if want[ws[j].term] {
				seen[ws[j].term] = true
			}
		}
		if len(seen) > best {
			best, bestAt = len(seen), i
		}
	}
	// Start a few words before the first match, for context.
	from := max(bestAt-4, 0)
	to := min(from+snippetLen, len(ws)) - 1
	s := strings.Join(strings.Fields(text[ws[from].start:ws[to].end]), " ")
	if from > 0 {
		s = "…" + s
	}
	if to < len(ws)-1 {
		s += "…"
	}
	return s
}
