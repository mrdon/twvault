package tw103d

import (
	"encoding/json"
	"testing"

	"github.com/mrdon/twvault/internal/events/twtext"
)

// The StarDock's alignment errands, replayed on a session played on the
// emulator (registered 1.03d, December 2026): Ann (alignment 133) buys
// the Underground's password, posts a police reward on Cat (on the Ten
// Most Wanted List), tries one on Bob (not on it), places contracts on
// Bob, Zed (no such trader) and Bob again for more than she has, then
// gives a wrong password. 103d_underground_barred.jsonl is Ann at 400
// turned away at the door.

const theUGPassword = "BEWARE THE JAWS THAT BITE!"

func TestReplayUndergroundPassword(t *testing.T) {
	d := replay(t, "103d_underground.jsonl", 5, "underground_password", `{}`)
	if !d.OK || d.Password != theUGPassword {
		t.Errorf("password: %+v", d)
	}
}

func TestReplayPoliceBounty(t *testing.T) {
	d := replay(t, "103d_underground.jsonl", 17, "police_bounty", `{"who":"cat","credits":30000}`)
	if !d.OK || d.Alignment == nil || *d.Alignment != 30 {
		t.Errorf("on Cat: %+v", d)
	}
	d = replay(t, "103d_underground.jsonl", 26, "police_bounty", `{"who":"Bob","credits":30000}`)
	if d.OK || d.Reason != "no_target" || d.Error != "Bob is not on the Ten Most Wanted List (it lists Cat)" {
		t.Errorf("on Bob: %+v", d)
	}
}

func TestReplayUndergroundBounty(t *testing.T) {
	for _, c := range []struct {
		start  int64
		args   string
		ok     bool
		reason string
		moved  int
	}{
		{34, `{"who":"Bob","credits":400000,"password":"` + theUGPassword + `"}`, true, "", -1600},
		{46, `{"who":"Zed","credits":1000,"password":"` + theUGPassword + `"}`, false, "no_target", 0},
		{56, `{"who":"Bob","credits":99999999,"password":"` + theUGPassword + `"}`, false, "credits", 0},
		{68, `{"who":"Bob","credits":1000,"password":"WRONG"}`, false, "refused", 0},
	} {
		d := replay(t, "103d_underground.jsonl", c.start, "underground_bounty", c.args)
		if d.OK != c.ok || d.Reason != c.reason || c.ok && (d.Alignment == nil || *d.Alignment != c.moved) {
			t.Errorf("%s: %+v", c.args, d)
		}
	}
	d := replay(t, "103d_underground_barred.jsonl", 5, "underground_bounty", `{"who":"Bob","credits":1000,"password":"x"}`)
	if d.OK || d.Reason != "refused" || d.Error != "the Underground turns away good traders (alignment 200 or more)" {
		t.Errorf("barred: %+v", d)
	}
}

func TestUndergroundArgs(t *testing.T) {
	a := newActions()
	for _, c := range []struct{ action, args string }{
		{"underground_bounty", `{"who":"Bob","credits":100}`},
		{"underground_bounty", `{"credits":100,"password":"p"}`},
		{"police_bounty", `{"who":"Bob"}`},
		{"police_bounty", `{"who":"Bob","credits":-5}`},
	} {
		if _, err := a.New(c.action, []byte(c.args)); err == nil {
			t.Errorf("%s %s: no error", c.action, c.args)
		}
	}
}

// The decoder's notices for the same session: the password, both
// bounties (with whom and how much), the alignment each moved, and the
// door's refusals.
func TestUndergroundNotices(t *testing.T) {
	type got struct {
		kind, who, password string
		count               int
	}
	var all []got
	for _, name := range []string{"103d_underground.jsonl", "103d_underground_barred.jsonl"} {
		dec := &twtext.Decoder{}
		for _, tr := range capture(t, name) {
			for _, e := range dec.Turn(tr) {
				b, _ := json.Marshal(e)
				var n struct {
					Type, Kind, Who, Password string
					Count                     int
				}
				json.Unmarshal(b, &n)
				switch n.Kind {
				case "underground_password", "bounty_posted", "contract_posted", "underground_turned_away", "underground_barred":
					all = append(all, got{n.Kind, n.Who, n.Password, n.Count})
				case "alignment_changed":
					if tr.Seq > 5 { // not the login's
						all = append(all, got{n.Kind, "", "", n.Count})
					}
				}
			}
		}
	}
	want := []got{
		{"underground_password", "", theUGPassword, 0},
		{"alignment_changed", "", "", 30},
		{"bounty_posted", "Cat", "", 30000},
		{"alignment_changed", "", "", -1600},
		{"contract_posted", "BOB", "", 400000},
		{"underground_turned_away", "", "", 0},
		{"underground_barred", "", "", 0},
	}
	if len(all) != len(want) {
		t.Fatalf("notices %+v, want %+v", all, want)
	}
	for i := range want {
		if all[i] != want[i] {
			t.Errorf("notice %d = %+v, want %+v", i, all[i], want[i])
		}
	}
}
