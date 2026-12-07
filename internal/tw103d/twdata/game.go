package twdata

// Game is the general record at the start of TWDATA.DAT: the settings a
// sysop changes with TEDIT, and the game's day. Its first 248 bytes are
// read and written here (players start at byte 252, per TWFiles); it
// spans the file's first two 126-byte records.
//
// How each setting's offset was checked, against TWDATA.DAT from a
// fresh BIGBANG -LOCL in the emulator (package settings' testdata holds
// the records):
//
//   - TEDIT's "General information, screen one" (unregistered copies
//     may edit it) was used to change each value, and TWDATA.DAT diffed:
//     bigbang.gen became tedit-screen1.gen.
//   - Screen two can't be edited by an unregistered TEDIT, so values
//     were written at the offsets instead and TEDIT's screen two showed
//     them (screen2-patched.gen: Ferrengi 1 in 12, aliens 1 in 17,
//     aliases locked out, StarDock shown). TEDIT's save from screen one
//     also wrote its defaults (30, 30) at the two move-odds offsets.
//   - The corp, planet, colonist, FedSpace and photon fields were found
//     the same way: distinct values written at candidate offsets, and
//     TEDIT's screens one and two showed each where expected
//     (more-patched.gen: 7 traders per corp, 9 planets per sector, 751
//     colonists a day, FedSpace limit 17, photon wave 13 seconds; 803 at
//     242 was the daily log limit, and 11, 19 and 23 at 106, 114 and
//     116 showed nowhere). The game's own status screen (V) then showed
//     the same values to a player.
type Game struct {
	StarDock          int // 90: the StarDock's sector
	FerrengiMove      int // 96: 1 in N moves; BIGBANG leaves 0, TEDIT shows 30
	AlienMove         int // 98: likewise
	LockAliases       int // 104: 1 makes traders use their real names
	PhotonDuration    int // 108: seconds; 0 turns photon missiles off
	ShowStarDock      int // 110: 1 lists the StarDock's sector in the status
	FedSpaceShipLimit int // 112: 151 is no limit
	TurnsPerDay       int // 214
	MaxCorpMembers    int // 218: 0 is no limit
	InitialFighters   int // 222
	InitialCredits    int // 224
	InitialHolds      int // 226
	InactiveDays      int // 228: days before an idle trader is deleted
	// Day is the game's day counter (a word), which citadel builds
	// finish against.
	Day              int
	FerrengiRegen    int // 232: percent a night
	MaxPlanetsSector int // 236
	ColonistRegen    int // 240: colonists born on Terra a day

	raw [GameSize]byte
}

// GameSize is the bytes of the general record read and written.
const GameSize = 248

// Games is the general record: one, record 0.
var Games = Kind[Game]{Table{File: DataFile, Size: GameSize}, DecodeGame, Game.Encode}

// gameInts are the general record's settings: Pascal integers.
var gameInts = []struct {
	off int
	get func(*Game) *int
}{
	{90, func(g *Game) *int { return &g.StarDock }},
	{96, func(g *Game) *int { return &g.FerrengiMove }},
	{98, func(g *Game) *int { return &g.AlienMove }},
	{104, func(g *Game) *int { return &g.LockAliases }},
	{108, func(g *Game) *int { return &g.PhotonDuration }},
	{110, func(g *Game) *int { return &g.ShowStarDock }},
	{112, func(g *Game) *int { return &g.FedSpaceShipLimit }},
	{214, func(g *Game) *int { return &g.TurnsPerDay }},
	{218, func(g *Game) *int { return &g.MaxCorpMembers }},
	{222, func(g *Game) *int { return &g.InitialFighters }},
	{224, func(g *Game) *int { return &g.InitialCredits }},
	{226, func(g *Game) *int { return &g.InitialHolds }},
	{228, func(g *Game) *int { return &g.InactiveDays }},
	{232, func(g *Game) *int { return &g.FerrengiRegen }},
	{236, func(g *Game) *int { return &g.MaxPlanetsSector }},
	{240, func(g *Game) *int { return &g.ColonistRegen }},
}

const gameDay = 230 // word

// DecodeGame decodes the general record (at least GameSize bytes).
func DecodeGame(b []byte) Game {
	g := Game{Day: Word(b, gameDay)}
	copy(g.raw[:], b)
	for _, f := range gameInts {
		*f.get(&g) = Int16(b, f.off)
	}
	return g
}

// Encode is the record with g's fields written over the bytes it was
// decoded from.
func (g Game) Encode() ([]byte, error) {
	b := g.raw[:]
	for _, f := range gameInts {
		if err := putInt16(b, f.off, *f.get(&g)); err != nil {
			return nil, err
		}
	}
	return b, putWord(b, gameDay, g.Day)
}

// ReadGame reads the general record of the game in dir.
func ReadGame(dir string) (Game, error) { return Games.Read(dir, 0) }

// WriteGame replaces the general record of the game in dir.
func WriteGame(dir string, g Game) error { return Games.Write(dir, 0, g) }
