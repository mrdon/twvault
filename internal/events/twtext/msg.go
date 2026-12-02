package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	// "Received from Zed at 12:00:59 PM S.D. 12/02/38:" then "> body"
	// lines: 1.03d's mail, shown at login and by the computer's M.
	receivedRe = regexp.MustCompile(`^Received from (.+?) at .+ S\.D\. .+:$`)
	// TODO(3.x): live messages, once captured from a real 3.x session:
	// fedcomm ("Incoming transmission from X on Federation comm-link:"),
	// subspace radio ("... on channel N:") and hails.
)

// systemSenders are 1.03d's mail senders that are the game itself.
var systemSenders = map[string]bool{"The Ferrengi": true, "Deployed Fighters": true,
	"Shipboard Computer": true, "Shipboard Computers": true, "The Federation": true}

// ParseMessages returns the messages in text.
func ParseMessages(text string) []*events.Msg {
	var out []*events.Msg
	var cur *events.Msg
	var body []string
	end := func() {
		if cur != nil {
			cur.Body = strings.Join(body, "\n")
			out = append(out, cur)
		}
		cur, body = nil, nil
	}
	for _, l := range lines(text) {
		if m := receivedRe.FindStringSubmatch(l); m != nil {
			end()
			cur = &events.Msg{Channel: "private", From: m[1]}
			cur.Source = events.SourceText
			if systemSenders[m[1]] {
				cur.Channel = "system"
			}
			continue
		}
		if cur == nil {
			continue
		}
		if b, ok := strings.CutPrefix(l, ">"); ok {
			body = append(body, strings.TrimPrefix(b, " "))
			continue
		}
		end()
	}
	end()
	return out
}

// noticeRules match lines reporting something that happened to the
// player. Their text is from the 1.03d program's strings.
// TODO: check each against a live session; add 3.x's.
var noticeRules = []struct {
	kind string
	re   *regexp.Regexp // groups: who, count, sector, by name
}{
	{"busted", regexp.MustCompile(`Suddenly you're Busted!`)},
	{"probe_destroyed", regexp.MustCompile(`^Your fighters in sector (?P<sector>\d+) destroyed a Sub Space Ether Probe`)},
	{"fighters_destroyed", regexp.MustCompile(`^(?P<who>.+?) destroyed (?P<count>[\d,]+) fighters\.`)},
}

// ParseNotices returns the notices in text.
func ParseNotices(text string) []*events.Notice {
	var out []*events.Notice
	for _, l := range lines(text) {
		for _, r := range noticeRules {
			m := r.re.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			n := &events.Notice{Kind: r.kind, Text: strings.TrimSpace(l)}
			n.Source = events.SourceText
			for i, name := range r.re.SubexpNames() {
				switch name {
				case "who":
					n.Who = m[i]
				case "count":
					if c, ok := atoi(m[i]); ok {
						n.Count = &c
					}
				case "sector":
					if c, ok := atoi(m[i]); ok {
						n.Sector = &c
					}
				}
			}
			out = append(out, n)
			break
		}
	}
	return out
}
