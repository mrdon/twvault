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
