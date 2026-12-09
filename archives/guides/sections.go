package guides

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// A guide's files are long (Iago's is 260 KB), so search and links work
// on sections: runs of whole paragraphs, cut at the guide's own headings
// and separators, else once they grow past maxSection. A file's sections
// are contiguous byte ranges of its Text, so joined they are the file
// and a page can mark each one where it starts. Their IDs are stable as
// long as the file and this splitter are: the files are checked against
// their SHA-256, so only a change here moves them.

const (
	minSection = 400  // a separator ends a section only past this size
	maxSection = 2000 // a section ends at the paragraph that would pass it
)

// Site is where the vault serves the guides: a guide's page is
// Site+ID+".html", a section's anchor on it "s-"+section ID.
const Site = "https://twvault.twdata.org/guides/"

// Section is a part of one guide file.
type Section struct {
	Guide string // the guide's ID
	ID    string // unique in the guide: the file's name, "-", its number there
	File  string // the file's base name
	Title string // the guide's heading over it, else the file's name
	// Start and End are its byte range in the file's Text.
	Start, End int
	Text       string
}

// Anchor is the section's fragment on its guide's page.
func (s Section) Anchor() string { return "s-" + s.ID }

// URL is the section on the vault's guide page.
func (s Section) URL() string { return Site + s.Guide + ".html#" + s.Anchor() }

// Sections splits every file of the guide.
func (g Guide) Sections() ([]Section, error) {
	var out []Section
	for _, f := range g.Files {
		data, err := f.Read()
		if err != nil {
			return nil, err
		}
		text, err := g.Text(data)
		if err != nil {
			return nil, err
		}
		out = append(out, split(g.ID, f.Base(), text)...)
	}
	return out, nil
}

var notID = regexp.MustCompile(`[^A-Za-z0-9]+`)

// block is a run of non-blank lines (or one line of a run too long to
// keep whole), from start to the next block.
type block struct {
	start, end int
	lines      []string
}

// split cuts one file's text into sections.
func split(guide, file, text string) []Section {
	blocks := blocksOf(text)
	idBase := strings.Trim(notID.ReplaceAllString(file, "-"), "-")
	var out []Section
	var heads [3]string // the headings in force, by level
	var title string
	start, size := 0, 0
	closeAt := func(end int) {
		if end <= start {
			return
		}
		if size == 0 && len(out) > 0 {
			// Only headings or separators: they lead the next section.
			return
		}
		t := title
		if t == "" {
			t = file
		}
		out = append(out, Section{Guide: guide, ID: idBase + "-" + strconv.Itoa(len(out)+1), File: file,
			Title: t, Start: start, End: end, Text: text[start:end]})
		start, size, title = end, 0, ""
	}
	for _, b := range blocks {
		if h, level, ok := heading(b.lines); ok {
			if size > 0 {
				closeAt(b.start)
			}
			heads[level] = h
			for l := level + 1; l < len(heads); l++ {
				heads[l] = ""
			}
			title = join(heads)
			continue
		}
		if rules(b.lines) {
			if size >= minSection {
				closeAt(b.end)
			}
			continue
		}
		n := b.end - b.start
		if size > 0 && size+n > maxSection {
			closeAt(b.start)
		}
		if title == "" {
			title = join(heads)
		}
		size += n
	}
	if size > 0 || len(out) == 0 {
		closeAt(len(text))
	} else {
		// Trailing headings or separators join the last section.
		last := &out[len(out)-1]
		last.End, last.Text = len(text), text[last.Start:]
	}
	return out
}

// join is the innermost two headings in force, outermost first.
func join(heads [3]string) string {
	var out []string
	for _, h := range heads {
		if h != "" {
			out = append(out, h)
		}
	}
	if len(out) > 2 {
		out = out[len(out)-2:]
	}
	return strings.Join(out, ": ")
}

// blocksOf is the text's paragraphs, each with the blank lines after
// it in its range; one longer than maxSection is cut between lines.
func blocksOf(text string) []block {
	var out []block
	off, inPara := 0, false
	for _, line := range strings.SplitAfter(text, "\n") {
		if strings.TrimSpace(line) == "" {
			if len(out) > 0 {
				out[len(out)-1].end = off + len(line)
			}
			inPara = false
		} else {
			if !inPara || out[len(out)-1].end-out[len(out)-1].start+len(line) > maxSection {
				out = append(out, block{start: off})
			}
			b := &out[len(out)-1]
			b.lines = append(b.lines, strings.TrimRight(line, "\n"))
			b.end = off + len(line)
			inPara = true
		}
		off += len(line)
	}
	if len(out) > 0 {
		out[0].start = 0 // leading blank lines too
	}
	return out
}

var (
	bracketHead = regexp.MustCompile(`^\[ *([^\]]{2,60}?) *\]`)
	romanHead   = regexp.MustCompile(`^(?:[IVX]{1,5})\.\s+(\S.*)$`)
	letterHead  = regexp.MustCompile(`^[A-Z]\.\s+(\S.*)$`)
	subjHead    = regexp.MustCompile(`^\s*Subj:\s*(\S.*?)\s*$`)
)

// heading is a block that names what follows, and its level: 0 for
// Iago's "[ Ferrengi ]" or a FidoNet message's subject, 1 for TWTIPS's
// "IV. YOUR SHIP" or a line in capitals, 2 for "A. StarMaster" or a
// line in title case (the Bible's "Basic Game Play").
func heading(lines []string) (string, int, bool) {
	for _, l := range lines {
		if m := subjHead.FindStringSubmatch(l); m != nil {
			return m[1], 0, true
		}
	}
	var text []string
	for _, l := range lines {
		if !rules([]string{l}) {
			text = append(text, l)
		}
	}
	if len(text) != 1 {
		return "", 0, false
	}
	l := strings.TrimSpace(text[0])
	if m := bracketHead.FindStringSubmatch(l); m != nil {
		return m[1], 0, true
	}
	if len(l) > 60 || strings.HasSuffix(l, ".") || strings.HasSuffix(l, ",") {
		return "", 0, false
	}
	if m := romanHead.FindStringSubmatch(l); m != nil && !isLower(m[1]) {
		return titleCase(m[1]), 1, true
	}
	if m := letterHead.FindStringSubmatch(l); m != nil {
		return m[1], 2, true
	}
	if capitals(l) {
		return titleCase(strings.TrimSuffix(l, ":")), 1, true
	}
	if titled(l) {
		return l, 2, true
	}
	return "", 0, false
}

// titled: a short line of words, most of them capitalised, that reads
// as a title rather than a sentence or a screen's line ("Sector : 1").
func titled(l string) bool {
	if strings.ContainsAny(l, ":=<>()[]") {
		return false
	}
	fs := strings.Fields(l)
	upper, wordsN := 0, 0
	for _, f := range fs {
		r := []rune(f)
		if !unicode.IsLetter(r[0]) {
			continue
		}
		wordsN++
		if unicode.IsUpper(r[0]) {
			upper++
		}
	}
	return wordsN >= 2 && wordsN <= 10 && upper*2 >= wordsN && unicode.IsUpper([]rune(fs[0])[0])
}

func isLower(s string) bool {
	r := []rune(s)
	return len(r) > 0 && unicode.IsLower(r[0])
}

// capitals: a line of words in capitals, at least four letters.
func capitals(l string) bool {
	letters := 0
	for _, r := range l {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsUpper(r) {
			letters++
		}
	}
	return letters >= 4
}

// titleCase is "YOUR SHIP" as "Your ship"; mixed case is left alone.
func titleCase(s string) string {
	if !capitals(s) {
		return s
	}
	r := []rune(strings.ToLower(s))
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// rules: every line is a separator ("---", "────", "═══").
func rules(lines []string) bool {
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if len([]rune(l)) < 3 || strings.TrimLeft(l, "-─═=_*~+") != "" {
			return false
		}
	}
	return len(lines) > 0
}
