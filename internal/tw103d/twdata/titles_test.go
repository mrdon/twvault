package twdata

import "testing"

// Titles the info display showed for patched experience and alignment
// (December 2026, scratch universe).
func TestRank(t *testing.T) {
	for _, c := range []struct {
		exp, align int
		want       string
	}{
		{0, 0, "Civilian"}, {1, 0, "Civilian"}, {2, 0, "Private"}, {3, 0, "Private 1st Class"},
		{5, 0, "Lance Corporal"}, {25, 0, "Gunnery Sergeant"}, {20007, 0, "Admiral"},
		{30436, 0, "Admiral"}, {30437, 0, "Fleet Admiral"}, {32767, 0, "Fleet Admiral"},
		{0, 32767, "Civilian"}, {0, -1, "Annoyance"}, {2, -1, "Nuisance 3rd Class"},
		{21, -1, "Menace 1st Class"}, {22, -1, "Smuggler 3rd Class"}, {147, -5, "Robber"},
		{18730, -1, "Enemy of Humankind"}, {18731, -1, "Heinous Overlord"},
		{20007, -515, "Heinous Overlord"}, {30437, -1, "Prime Evil"},
		// Past 32,767 the game sees a negative count ("-25536 points").
		{40000, 0, "Civilian"}, {65535, 0, "Civilian"},
	} {
		if got := (Player{Experience: c.exp, Alignment: c.align}).Rank(); got != c.want {
			t.Errorf("exp %d align %d: %q, want %q", c.exp, c.align, got, c.want)
		}
	}
}

// Ship records christened "Kelvin Star": the info display said
// "Bofors Merchant Cruiser" and "Animoso Merchant Cruiser".
func TestShipType(t *testing.T) {
	classes := []string{"*** Escape Pod ***", "Merchant Cruiser"}
	for _, c := range []struct {
		maker int
		want  string
	}{{13, "Bofors Merchant Cruiser"}, {22, "Animoso Merchant Cruiser"}} {
		rec := make([]byte, ShipSize)
		copy(rec, "\x0bKelvin Star")
		rec[ShipClassNum], rec[ShipMakerNum] = 1, byte(c.maker)
		s := DecodeShip(rec)
		if s.Name != "Kelvin Star" || s.Type(classes) != c.want {
			t.Errorf("maker %d: %q, %q", c.maker, s.Name, s.Type(classes))
		}
		if b, err := s.Encode(); err != nil || string(b) != string(rec) {
			t.Errorf("encode: %v", err)
		}
	}
}
