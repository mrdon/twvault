package presets

// tw3Stock are TW3's 16 stock ship classes, as TWGS's Gold ship records
// hold them, in 1.03d's class order. An edit's ship stats are what it
// changed from these.
//
// No table was published, so it comes from the archives: grouping the
// 68 archives with ship records into their 40 distinct ship sets (copies
// of one edit count once), the most common record of 14 of the 16
// classes is the same as in the Funsville edits, which left every ship
// alone. The Corporate FlagShip and Imperial StarShip have no majority
// (edits change them most); Funsville's are taken, and its Imperial
// StarShip matches the published 50,000 fighters, 2,000 shields and 1.5
// odds. TestTW3Stock checks this table against Funsville's bytes.
var tw3Stock = [16]ShipType{
	{Costs: [4]int{500, 4246, 4700, 5000}, MaxHolds: 5, InitHolds: 1, TurnsPerWarp: 6, MaxFighters: 50, MaxShields: 50,
		OffenseOdds: 8, MaxMines: 0, MaxBeacons: 0, MaxGenesis: 0, MaxPhotons: 0, MaxAttack: 10, LongRange: true, TransWarp: false, PlanetScan: false},
	{Costs: [4]int{10000, 1000, 20300, 10000}, MaxHolds: 75, InitHolds: 20, TurnsPerWarp: 3, MaxFighters: 2500, MaxShields: 400,
		OffenseOdds: 10, MaxMines: 50, MaxBeacons: 50, MaxGenesis: 5, MaxPhotons: 0, MaxAttack: 750, LongRange: true, TransWarp: false, PlanetScan: true},
	{Costs: [4]int{5000, 3000, 5200, 2750}, MaxHolds: 25, InitHolds: 10, TurnsPerWarp: 2, MaxFighters: 250, MaxShields: 100,
		OffenseOdds: 20, MaxMines: 0, MaxBeacons: 10, MaxGenesis: 0, MaxPhotons: 0, MaxAttack: 250, LongRange: true, TransWarp: false, PlanetScan: true},
	{Costs: [4]int{6000, 1000, 82800, 11000}, MaxHolds: 60, InitHolds: 12, TurnsPerWarp: 3, MaxFighters: 5000, MaxShields: 400,
		OffenseOdds: 13, MaxMines: 5, MaxBeacons: 5, MaxGenesis: 0, MaxPhotons: 10, MaxAttack: 2000, LongRange: false, TransWarp: false, PlanetScan: false},
	{Costs: [4]int{8000, 1000, 61500, 18000}, MaxHolds: 80, InitHolds: 16, TurnsPerWarp: 4, MaxFighters: 10000, MaxShields: 750,
		OffenseOdds: 16, MaxMines: 25, MaxBeacons: 50, MaxGenesis: 1, MaxPhotons: 0, MaxAttack: 3000, LongRange: true, TransWarp: false, PlanetScan: true},
	{Costs: [4]int{10000, 5000, 120000, 28500}, MaxHolds: 85, InitHolds: 20, TurnsPerWarp: 3, MaxFighters: 20000, MaxShields: 1500,
		OffenseOdds: 12, MaxMines: 100, MaxBeacons: 100, MaxGenesis: 10, MaxPhotons: 0, MaxAttack: 6000, LongRange: true, TransWarp: true, PlanetScan: true},
	{Costs: [4]int{27000, 1000, 10400, 25200}, MaxHolds: 250, InitHolds: 50, TurnsPerWarp: 6, MaxFighters: 200, MaxShields: 500,
		OffenseOdds: 6, MaxMines: 0, MaxBeacons: 10, MaxGenesis: 5, MaxPhotons: 0, MaxAttack: 100, LongRange: false, TransWarp: false, PlanetScan: true},
	{Costs: [4]int{27000, 1000, 11050, 12900}, MaxHolds: 125, InitHolds: 50, TurnsPerWarp: 4, MaxFighters: 400, MaxShields: 1000,
		OffenseOdds: 8, MaxMines: 1, MaxBeacons: 20, MaxGenesis: 2, MaxPhotons: 0, MaxAttack: 125, LongRange: true, TransWarp: false, PlanetScan: true},
	{Costs: [4]int{15000, 2000, 9600, 6800}, MaxHolds: 65, InitHolds: 30, TurnsPerWarp: 2, MaxFighters: 300, MaxShields: 500,
		OffenseOdds: 8, MaxMines: 2, MaxBeacons: 20, MaxGenesis: 2, MaxPhotons: 0, MaxAttack: 100, LongRange: true, TransWarp: false, PlanetScan: true},
	{Costs: [4]int{23000, 10000, 231000, 65000}, MaxHolds: 150, InitHolds: 40, TurnsPerWarp: 4, MaxFighters: 50000, MaxShields: 2000,
		OffenseOdds: 15, MaxMines: 125, MaxBeacons: 150, MaxGenesis: 10, MaxPhotons: 5, MaxAttack: 10000, LongRange: true, TransWarp: true, PlanetScan: true},
	{Costs: [4]int{6000, 10000, 48000, 15000}, MaxHolds: 50, InitHolds: 12, TurnsPerWarp: 3, MaxFighters: 10000, MaxShields: 3000,
		OffenseOdds: 12, MaxMines: 5, MaxBeacons: 5, MaxGenesis: 1, MaxPhotons: 0, MaxAttack: 1000, LongRange: true, TransWarp: true, PlanetScan: false},
	{Costs: [4]int{10000, 10000, 29000, 12300}, MaxHolds: 73, InitHolds: 20, TurnsPerWarp: 3, MaxFighters: 5000, MaxShields: 2000,
		OffenseOdds: 14, MaxMines: 50, MaxBeacons: 50, MaxGenesis: 5, MaxPhotons: 0, MaxAttack: 1000, LongRange: true, TransWarp: false, PlanetScan: true},
	{Costs: [4]int{10000, 10000, 39500, 13000}, MaxHolds: 80, InitHolds: 20, TurnsPerWarp: 3, MaxFighters: 5000, MaxShields: 750,
		OffenseOdds: 14, MaxMines: 25, MaxBeacons: 50, MaxGenesis: 2, MaxPhotons: 0, MaxAttack: 2000, LongRange: true, TransWarp: false, PlanetScan: true},
	{Costs: [4]int{15000, 10000, 10500, 6750}, MaxHolds: 60, InitHolds: 30, TurnsPerWarp: 2, MaxFighters: 750, MaxShields: 750,
		OffenseOdds: 11, MaxMines: 5, MaxBeacons: 20, MaxGenesis: 1, MaxPhotons: 0, MaxAttack: 250, LongRange: true, TransWarp: false, PlanetScan: true},
	{Costs: [4]int{5000, 10000, 25000, 7500}, MaxHolds: 50, InitHolds: 10, TurnsPerWarp: 4, MaxFighters: 2500, MaxShields: 4000,
		OffenseOdds: 10, MaxMines: 50, MaxBeacons: 10, MaxGenesis: 1, MaxPhotons: 0, MaxAttack: 800, LongRange: true, TransWarp: false, PlanetScan: false},
	{Costs: [4]int{28000, 10000, 10300, 15300}, MaxHolds: 150, InitHolds: 50, TurnsPerWarp: 4, MaxFighters: 300, MaxShields: 600,
		OffenseOdds: 5, MaxMines: 0, MaxBeacons: 20, MaxGenesis: 1, MaxPhotons: 0, MaxAttack: 150, LongRange: true, TransWarp: false, PlanetScan: true},
}
