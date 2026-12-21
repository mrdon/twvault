package main

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"time"
)

// logRecord is one slog text-format line: time, level, msg and the
// remaining attributes in order.
type logRecord struct {
	Time  time.Time
	Level string
	Msg   string
	Keys  []string
	Attrs map[string]string
}

func (r logRecord) get(k string) string { return r.Attrs[k] }

// parseSlogLine reads one line of slog's TextHandler output. Values are
// either bare (up to the next space) or Go-quoted strings. It reports
// false for lines that aren't slog records (panics, tee'd junk).
func parseSlogLine(line string) (logRecord, bool) {
	rec := logRecord{Attrs: map[string]string{}}
	s := strings.TrimSpace(line)
	for s != "" {
		eq := strings.IndexByte(s, '=')
		if eq <= 0 || strings.ContainsAny(s[:eq], " \"") {
			return rec, false
		}
		key := s[:eq]
		s = s[eq+1:]
		val, rest, ok := slogValue(s)
		if !ok {
			return rec, false
		}
		s = strings.TrimLeft(rest, " ")
		switch key {
		case "time":
			t, err := time.Parse(time.RFC3339Nano, val)
			if err != nil {
				return rec, false
			}
			rec.Time = t
		case "level":
			rec.Level = val
		case "msg":
			rec.Msg = val
		default:
			rec.Keys = append(rec.Keys, key)
			rec.Attrs[key] = val
		}
	}
	return rec, !rec.Time.IsZero() && rec.Msg != ""
}

// slogValue splits one value off the front of s.
func slogValue(s string) (val, rest string, ok bool) {
	if strings.HasPrefix(s, `"`) {
		q, err := strconv.QuotedPrefix(s)
		if err != nil {
			return "", "", false
		}
		v, err := strconv.Unquote(q)
		if err != nil {
			return "", "", false
		}
		return v, s[len(q):], true
	}
	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i], s[i:], true
	}
	return s, "", true
}

// readSlog parses every slog record in r, skipping lines that aren't.
func readSlog(r io.Reader) ([]logRecord, error) {
	var out []logRecord
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		if rec, ok := parseSlogLine(sc.Text()); ok {
			out = append(out, rec)
		}
	}
	return out, sc.Err()
}
