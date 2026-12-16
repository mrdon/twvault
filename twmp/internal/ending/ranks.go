package ending

// The game's rank ladder, for the experience centrepiece. twmp may not
// import the data files' layout (twdata: architecture_test.go), so the
// tables are copied here; ranks_test.go keeps them equal to twdata's.

// goodRanks are the titles of a trader whose alignment is 0 or more.
var goodRanks = [...]string{
	"Civilian", "Private", "Private 1st Class", "Lance Corporal", "Corporal", "Sergeant",
	"Staff Sergeant", "Gunnery Sergeant", "1st Sergeant", "Sergeant Major", "Warrant Officer",
	"Chief Warrant Officer", "Ensign", "Lieutenant J.G.", "Lieutenant", "Lieutenant Commander",
	"Commander", "Captain", "Commodore", "Rear Admiral", "Vice Admiral", "Admiral", "Fleet Admiral",
}

// evilRanks are the titles of a trader whose alignment is below 0.
var evilRanks = [...]string{
	"Annoyance", "Nuisance 3rd Class", "Nuisance 2nd Class", "Nuisance 1st Class",
	"Menace 3rd Class", "Menace 2nd Class", "Menace 1st Class", "Smuggler 3rd Class",
	"Smuggler 2nd Class", "Smuggler 1st Class", "Smuggler Savant", "Robber", "Terrorist",
	"Pirate", "Infamous Pirate", "Notorious Pirate", "Dread Pirate", "Galactic Scourge",
	"Enemy of the State", "Enemy of the People", "Enemy of Humankind", "Heinous Overlord",
	"Prime Evil",
}

// floors are the experience each rank level starts at (level 0: 0).
var floors = [len(goodRanks)]int64{0, 2, 3, 4, 6, 9, 14, 22, 35, 56, 91, 147, 238, 386, 627,
	1018, 1654, 2687, 4366, 7094, 11527, 18731, 30437}

// rankLevel is the level of a trader with this much experience. The
// game compares the stored word as a signed integer, so past 32,767 it
// shows the lowest rank, as twdata.RankLevel says.
func rankLevel(experience int64) int {
	e := int64(int16(uint16(experience)))
	n := 0
	for n+1 < len(floors) && e >= floors[n+1] {
		n++
	}
	return n
}

// Rank is the title the game gives a trader of this alignment and
// experience, as twdata.Player.Rank does (twmp may not import twdata).
func Rank(alignment int, experience int64) string {
	if alignment < 0 {
		return evilRanks[rankLevel(experience)]
	}
	return goodRanks[rankLevel(experience)]
}
