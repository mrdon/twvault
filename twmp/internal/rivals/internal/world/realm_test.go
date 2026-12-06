package world

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The day after a trader went through the realm (captured: Krell
// Passer's ship fought six of Zed's claims, 50 fighters each, losing
// to the offensive ones in 460): the mail takes 30 off 460, the free
// listing then says 15 are left there, and the sector the ship sits in
// shows its own 50. Sectors listed that were never claimed (guards,
// beacons) don't join the realm.
func TestRealmFromTheDay(t *testing.T) {
	w := New()
	for _, s := range []int{89, 104, 254, 309, 460, 546} {
		w.Claim(s, 50)
	}
	w.Claim(777, 50) // claimed, yet gone from the listing: destroyed
	before := w.RealmFighters()
	w = replayInto(t, w, "day_realm.jsonl")
	if got := w.Claimed(460); got != 15 {
		t.Errorf("460 holds %d, want 15 as listed", got)
	}
	if got := w.Claimed(777); got != 0 || !w.IsClaimed(777) {
		t.Errorf("777 holds %d (claimed %v), want 0 and still claimed, to refill", got, w.IsClaimed(777))
	}
	if w.Claimed(104) != 50 || len(w.Claims()) != 7 {
		t.Errorf("claims %v, 104 holds %d", w.Claims(), w.Claimed(104))
	}
	if w.RealmFighters() != before-35-50 || w.Realm.Listed == "" {
		t.Errorf("realm %d fighters, listed %q", w.RealmFighters(), w.Realm.Listed)
	}
	// A fall from a full stack is a hit, once (460: the mail, then the
	// listing), so the sectors a trader passes get thicker stacks.
	if w.Realm.Hits[460] != 1 || w.Realm.Hits[777] != 1 || w.Realm.Hits[104] != 0 {
		t.Errorf("hits %v", w.Realm.Hits)
	}
}

// Guards left with a parked ship in a claimed sector share its count
// and go back aboard in the morning: they aren't the realm's.
func TestRealmParkedIn(t *testing.T) {
	w := New()
	w.Claim(104, 50)
	w.ParkedAt, w.ParkedWith = 104, 300
	w.Apply("sector", []byte(`{"type":"sector","sector":104,"fighters":{"count":350,"owner":"yours","mode":"toll"}}`))
	if got := w.Claimed(104); got != 50 {
		t.Errorf("104 holds %d of the realm's, want 50", got)
	}
	w.Apply("notice", []byte(`{"type":"notice","kind":"lane_cleared","sector":104,"count":350,"product":"fighters"}`))
	if w.IsClaimed(104) || !w.Lane(104) {
		t.Errorf("a cleared lane stays claimed (%v) or isn't a lane (%v)", w.IsClaimed(104), w.Lane(104))
	}
}

// replayInto feeds a captured stream from testdata to w.
func replayInto(t *testing.T, w *World, name string) *World {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		var h struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(sc.Bytes(), &h); err != nil {
			t.Fatal(err)
		}
		w.Apply(h.Type, sc.Bytes())
	}
	return w
}
