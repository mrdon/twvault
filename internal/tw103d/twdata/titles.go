package twdata

// The names the info display builds from numbers in the records: the
// rank title from experience and alignment, the ship's maker. Both are
// constant tables in TW2002.EXE (String[22] and String[20] slots), which
// nothing patches, so they are copied here. The class names are in the
// program too but a game may rename them: see package ships.

// GoodRanks are the titles of a trader whose alignment is 0 or more,
// by rank level.
var GoodRanks = [RankLevels]string{
	"Civilian", "Private", "Private 1st Class", "Lance Corporal", "Corporal", "Sergeant",
	"Staff Sergeant", "Gunnery Sergeant", "1st Sergeant", "Sergeant Major", "Warrant Officer",
	"Chief Warrant Officer", "Ensign", "Lieutenant J.G.", "Lieutenant", "Lieutenant Commander",
	"Commander", "Captain", "Commodore", "Rear Admiral", "Vice Admiral", "Admiral", "Fleet Admiral",
}

// EvilRanks are the titles of a trader whose alignment is below 0.
var EvilRanks = [RankLevels]string{
	"Annoyance", "Nuisance 3rd Class", "Nuisance 2nd Class", "Nuisance 1st Class",
	"Menace 3rd Class", "Menace 2nd Class", "Menace 1st Class", "Smuggler 3rd Class",
	"Smuggler 2nd Class", "Smuggler 1st Class", "Smuggler Savant", "Robber", "Terrorist",
	"Pirate", "Infamous Pirate", "Notorious Pirate", "Dread Pirate", "Galactic Scourge",
	"Enemy of the State", "Enemy of the People", "Enemy of Humankind", "Heinous Overlord",
	"Prime Evil",
}

// RankLevels is how many rank titles each side has.
const RankLevels = 23

// rankFloors are the experience each level above Civilian starts at,
// found by patching a scratch trader's experience and reading the info
// display (December 2026). They grow as a Fibonacci sequence does.
var rankFloors = [RankLevels - 1]int{2, 3, 4, 6, 9, 14, 22, 35, 56, 91, 147, 238, 386, 627,
	1018, 1654, 2687, 4366, 7094, 11527, 18731, 30437}

// RankLevel is the rank level of a trader with this much experience.
// The game compares the stored word as a signed integer: past 32,767
// the info display shows a negative count and the lowest rank.
func RankLevel(experience int) int {
	exp := int(int16(uint16(experience)))
	n := 0
	for n < len(rankFloors) && exp >= rankFloors[n] {
		n++
	}
	return n
}

// Rank is the trader's rank title, as the info display puts it before
// their name.
func (p Player) Rank() string {
	if p.Alignment < 0 {
		return EvilRanks[RankLevel(p.Experience)]
	}
	return GoodRanks[RankLevel(p.Experience)]
}

// Makers are the shipyards a new ship is built by, at random: the info
// display's ship type is the maker, then the class ("Bofors Merchant
// Cruiser").
var Makers = [...]string{
	"Markham Space Tech", "Atomo Ind", "Mainstay Ltd", "Martel Matra", "Pescador", "Mammongam",
	"IonStream", "AldenShrike", "QuadStar", "Antarian", "Bitubo", "4 Dragons Ltd", "Seeschlange",
	"Bofors", "Murene", "Talos", "Axis Industries", "Provornyy", "Dzerhinsky", "Sovremenny",
	"Sverdlov", "Impetuoso", "Animoso", "Le Richelieu", "Yokotosaki", "Martin Ind", "Kvertoo",
}

// Type is the ship's type as the info display shows it, given the
// game's class names: its maker's name, then its class's.
func (s Ship) Type(classes []string) string {
	if s.Class < 0 || s.Class >= len(classes) {
		return ""
	}
	if s.Maker < 0 || s.Maker >= len(Makers) {
		return classes[s.Class]
	}
	return Makers[s.Maker] + " " + classes[s.Class]
}
