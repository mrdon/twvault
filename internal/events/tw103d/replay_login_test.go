package tw103d

import "testing"

// A new trader's first login: the news, the BBS name, the ship's name.
func TestReplayLogin(t *testing.T) {
	d := replay(t, "103d_new_trader.jsonl", 1, "login", `{"ship":"Hauler"}`)
	if !d.OK || d.Sector == nil || *d.Sector != 1 {
		t.Errorf("login: %+v", d)
	}
}

// An alias and a ship's name; an alias already taken (asked again, it
// is not typed again); and a returning trader, only pages to the
// command prompt.
func TestReplayLoginAlias(t *testing.T) {
	d := replay(t, "103d_new_alias.jsonl", 1, "login", `{"ship":"Anvil","alias":"Hammerhead"}`)
	if !d.OK || *d.Sector != 1 {
		t.Errorf("alias: %+v", d)
	}
	d = replay(t, "103d_alias_taken.jsonl", 1, "login", `{"ship":"Thorn","alias":"Viper"}`)
	if d.OK || d.Reason != "refused" || d.Error != "Sorry, you cannot use the name VIPER, its already in use." {
		t.Errorf("taken: %+v", d)
	}
	d = replay(t, "103d_returning.jsonl", 1, "login", `{}`)
	if !d.OK || *d.Sector != 342 {
		t.Errorf("returning: %+v", d)
	}
}
