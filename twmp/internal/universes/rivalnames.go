package universes

import (
	"math/rand/v2"
	"strings"
)

// Made-up trader names for new rivals: a first name and a surname,
// paired at random, so each game's rivals differ. The creator can
// change them. Every pairing follows the handle rules (CheckRivals).
var (
	rivalFirst = []string{"Krell", "Vask", "Oro", "Tamsin", "Drax", "Mirela", "Quill", "Soren", "Juno",
		"Baako", "Ixa", "Corvin", "Nadia", "Rook", "Talia", "Zev", "Lyra", "Okon", "Petra", "Halden",
		"Brix", "Sable", "Teodor", "Wren", "Kasimir", "Ingrid", "Raza", "Silas", "Mae", "Orrin"}
	rivalLast = []string{"Vance", "Marr", "Okafor", "Tull", "Reyes", "Kade", "Voss", "Strand", "Ashby",
		"Kerrow", "Brisk", "Calder", "Holt", "Fenn", "Sato", "Quarry", "Duval", "Thorne", "Pike",
		"Moreau", "Lusk", "Varga", "Crane", "Imre", "Rask", "Doyle", "Wilde", "Ostrov", "Hale", "Kirn"}
)

// RivalNames are n made-up names for new rivals, none of them in taken
// (ignoring case), nor the same as one another.
func RivalNames(n int, taken []string) []string {
	seen := map[string]bool{}
	for _, t := range taken {
		seen[strings.ToLower(strings.TrimSpace(t))] = true
	}
	var out []string
	for tries := 0; len(out) < n && tries < 1000; tries++ {
		name := rivalFirst[rand.IntN(len(rivalFirst))] + " " + rivalLast[rand.IntN(len(rivalLast))]
		if !seen[strings.ToLower(name)] {
			seen[strings.ToLower(name)] = true
			out = append(out, name)
		}
	}
	return out
}

// RandomRivalPresets are n rival presets picked at random, differing
// where there are enough, so a game's rivals play in different ways.
func RandomRivalPresets(n int) []string {
	ps := RivalPresets()
	rand.Shuffle(len(ps), func(i, j int) { ps[i], ps[j] = ps[j], ps[i] })
	out := make([]string, n)
	for i := range out {
		out[i] = ps[i%len(ps)]
	}
	return out
}
