// Package knobs holds the numbers rivals play by: thresholds, budgets
// and weights that are judgement calls, not facts about the game. They
// live in one place so a season can be replayed with other values to
// tune them (twmp/internal/rivals/season_test.go reads
// TWMP_RIVALS_KNOBS). Facts about 1.03d (the tax, the bank's limit,
// prices) stay as constants beside the code that uses them.
package knobs

import (
	"encoding/json"
	"fmt"
)

// Knobs are the tunable numbers. JSON names are the field names.
type Knobs struct {
	// Trading.
	MaxTries     int // docks without a fair trade before a pair is dropped
	PairsWanted  int // pairs known before choosing one
	ExploreMoves int // steps spent exploring a day, before choosing anyway
	RetryAfter   int // days a dropped pair rests
	// Choosing by expected pay (goals/pairs.go).
	ReportsPerChoice int // computer port reports asked before choosing a pair
	PickWithin       int // pairs paying within this percent of the best are picked by seed
	SwitchGain       int // percent more per turn another pair must pay to leave this one
	ExploreBelow     int // credits a hold a turn under which a rival explores rather than trade
	Haggle           int // the trade action's haggle: 0 auto, 1 none, 2 hard
	PortFloor        int // percent full a rival leaves a port's product at, at least

	// Shopping at class 0 ports.
	MinBuy      int // fewest of an item worth a trip
	GearShare   int // 1/GearShare of spare credits goes to fighters and shields
	ShieldFloor int // shields carried even while saving

	// Encounters.
	FleeMargin int // shields beyond two of a Ferrengi's parting shots (a fifth of its fighters each) to flee it; -1: never flee
	// FerrengiFight is the tenths of a Ferrengi's fighters a Boldness-5
	// rival sends to destroy it (a tenth less a point bolder, never
	// under 1.3: 400 against 360 fell short and lost all 400); -1:
	// never attack. brain/ferrengi.go has the measurements.
	FerrengiFight int

	// Ships.
	UpgradeGain int // a new ship must score UpgradeGain/10 times the old
	// ScoreHolds is the most holds a ship is credited with when ships
	// are compared (0: all). Ports seldom fill more a dock: seasons
	// measured 30-60 units a dock whatever the holds, so past this a
	// ship earns by its moves, not its holds.
	ScoreHolds     int
	UpgradeReserve int // credits left after a ship purchase
	PodReserve     int // the same, from an escape pod
	SpecsWorthAt   int // wealth before reading the catalogue pays
	ScoutAt        int // wealth before looking for the StarDock pays
	ScoutTurns     int // turns a day spent looking for it
	RichScout      int // wealth from which scouting gets 4 times the turns

	// The Hardware Emporium.
	ProbesKept    int // ether probes carried while pairs are scarce
	ProbesPerHunt int // probes sent before going to look
	OutfitSpare   int // credits kept back when buying gear

	// The bank.
	KeepAboard int // working capital not banked
	BankTurns  int // turns kept for the trip to the bank, above the moves

	// Errand trips a day.
	ShopTrips, ShipyardTrips, OutfitTrips, BankTrips int

	// Other traders.
	ThreatDays int // days a sighting of an armed trader counts as a threat
	GrudgeDays int // days an attack on the rival is remembered as one
	// Careful traders (goals/park.go): who counts as a threat, and
	// what answering one costs in turns.
	ArmedFrom     int // fighters seen aboard from which a trader is a threat: more than a Freighter carries
	WarshipAttack int // fighters per attack from which a ship class is a warship
	WrongedThreat int // fighters assumed of an attacker never seen
	ParkSlack     int // turns kept above the moves to the night's parking spot
	GuardDays     int // days a sector seen guarded by fighters alone stays danger
	WaryFrom      int // Caution from which armed strangers count as a threat, not only known attackers
	ParkTable     int // traders at the table (the rival too) from which every night ends parked, from day 2; 0 never
	// How far a rival goes to park (goals/park.go): at least ParkHops,
	// a hop more for each ParkHopCredits aboard, at most ParkHopsMax.
	ParkHops, ParkHopCredits, ParkHopsMax int
	TableFighters                         int // fighters carried at a hostile table with no deed seen, to leave on guard
	GuardShops                            int // extra shop trips a day for defence fighters, past ShopTrips
	GuardLate                             int // turns left from which defence fighters are bought even while saving for a ship
	Pickets                               int // fighters left behind in last night's parking spot each morning, a probe decoy; 0 none

	// The Strategist and ambitions (brain/strategist.go, brain/ambition.go).
	AmbitionDays   int // days between reconsidering the ambition
	AmbitionHold   int // added to the current ambition's score when reconsidering: commitment
	AmbitionMargin int // percent another ambition must score above the held one to replace it
	AmbitionTilt   int // percent added to the scores of the foci an ambition leans toward
	ExploreFocus   int // percent of the usual exploring an explore-focus day does
	// SpoilFrom is the percent of the game from which a rival with no
	// hope of its own win turns on the leader (brain/spoiler.go), and
	// SpoilShare the percent of the leader's share of its target below
	// which its own best share is hopeless; 0 turns spoiling off.
	SpoilFrom, SpoilShare int

	// Hunting (goals/hunt.go, goals/war.go): only rivals whose persona
	// Hunts.
	WarFighters int // fighters an attack is credited with at most when ships are compared
	HuntFrom    int // fighters aboard before a hunter goes hunting
	HuntPerRaid int // percent of the day's turns hunted, per point of Raid
	// HuntProbes is the ether probes a Raid-10 hunter carries and sends
	// a day (less for less Raid; twice as many in a ship with no long
	// range scanner), up to the 25 any ship holds, and no more than
	// ProbeSpend per mille of its wealth buys: probes cost no turns, so
	// a hunter looks with them and spends turns only to strike.
	HuntProbes int
	ProbeSpend int // per mille of its wealth a hunter spends on a day's probes
	// ProwlProbed is the tenths of ProwlTurns a hunter still walks the
	// lanes looking once its probes have found nothing: they saw most
	// of what a walk would.
	ProwlProbed int
	HuntAge     int // days a sighting is worth chasing (0: today only; every trader plays daily, so older ones have moved)
	HuntMargin  int // tenths: fighters taken against a ship's estimated defence
	GuardMargin int // tenths: fighters taken against guards (they fight hard)
	HuntRounds  int // attacks on one ship before breaking off
	HuntKeep    int // fighters a hunter never sends: it is not left defenceless
	ProwlTurns  int // turns a day spent looking for prey
	HuntGrudge  int // the score a grudge's weight adds to a target
	HuntArmy    int // fighters a Raid-10 hunter carries knowing no prey that needs more (less for less Raid); past it, its quarry sets the army (goals/war.go)
	// ArmTrip is the most turns a Boldness-10 hunter spends going to
	// buy the fighters for a ship it found too strong today, and back
	// to it, the same day (less for less Boldness; 0: never). A ship
	// seen today mostly stays put until tomorrow, when a rich one has
	// often cloaked again (goals/arm.go).
	ArmTrip int

	// Raiding planets (goals/plunder.go): rivals with Raid from
	// PlanetRaidFrom (a pirate, a warlord) land on other traders'
	// planets they have seen, fight the fighters guarding them, and
	// take their treasuries. Measured December 2026 (docs/events.md):
	// each planet fighter costs about 3.1 / the ship's odds of the
	// attacker's, each planetary shield about 20 / odds.
	PlanetRaidFrom int // Raid from which a rival raids planets
	PlanetLoss     int // tenths: fighters lost per planet fighter at odds 1
	ShieldLoss     int // fighters lost per planetary shield at odds 1
	PlanetMargin   int // tenths: fighters it wants aboard over the loss it expects
	PlanetHope     int // credits a Boldness-5 raider expects of a planet whose treasury it hasn't seen
	PlanetTurns    int // most turns a trip to a planet may take
	PlanetTrips    int // planets tried a day
	PlanetRetry    int // days before it tries a planet again
	PlanetClaim    int // Build + Defend from which it claims the planets it takes (keeps them); below, it leaves them to their owner, to raid again
	// HuntRest is the days a trader whose ship the rival destroyed is
	// left alone (unless it holds a grudge). 7 since hunters find prey
	// (merge3): at 3 a pirate killed one merchant every few days and
	// left it at a quarter of an unhunted merchant's worth.
	HuntRest int

	// Photons, cloaks and hiding (goals/gear.go, goals/park.go).
	PhotonWar    int // tenths: a hunter's weight on a ship that carries photon missiles, in games with them on
	HuntEvil     int // target score a trader below 0 alignment gets (cash aboard: no login tax)
	PhotonWalled int // times guards kept a hunter from a ship before it wants a photon ship
	PhotonsKept  int // photon missiles a hunter carries
	PhotonFrom   int // credits a target must look worth before a hunter spends a photon (40,000) on it
	// Cloaks (goals/cloak.go): credits aboard from which a rival sleeps
	// cloaked (25,000 a night), leaned by Caution and Hoard; when it
	// knows it is hunted (a threat seen, or it is evil), and when it
	// has seen no sign of a hunter.
	CloakAboard int
	CloakQuiet  int
	// CloakLapse is the percent of nights a rival forgets to cloak: a
	// difficulty dial, as a cloak in 1.03d can't be broken, so a rich
	// rival that never lapses can never be caught asleep.
	CloakLapse int
	// RichFighters is the fighters a rich, hunted Caution-5 rival
	// carries (by Caution: none at 0, twice at 10).
	RichFighters  int
	MineHit       int // shields a hunter allows per mine in a target's sector (a guess: not probed yet)
	TrickleGuards int // fewer guards than this are a flag, not danger: a rival fights its way in

	// Planets (goals/estate.go, goals/colonize.go).
	GenesisAt int // wealth before a builder makes its first planet
	// VaultAt is the wealth (aboard and banked) from which a merchant
	// makes a planet to keep its money in; other non-builders lean it
	// by Caution, Build and Hoard, and double it if they pay no tax
	// and see no hunter (goals/vault.go). 300k: a level 1 citadel takes
	// about five days from Genesis (colonists, products, four days of
	// building), so a merchant that starts at 300k (day 2) has it by
	// the time a million is aboard; at 1M the tax took half a
	// merchant's profit from day 6 to day 15.
	VaultAt int
	// VaultLevel is the citadel level a non-builder builds its planet
	// to: 2 keeps landers off the treasury and lets it sleep there.
	VaultLevel int
	// VaultTurns is the most turns a day a Build-5 non-builder spends
	// on its planet's colonists and products (leaned by Build), so the
	// planet never becomes its game. Not before its money has a
	// citadel it trusts: until then the estate's work comes first
	// (goals.Exposed).
	VaultTurns int
	// VaultGuard is the fighters a rival that doesn't hunt leaves on a
	// treasury planet of level 2 or more (goals/estate.go guard): from
	// level 2 a raider must destroy them to land, at about 3 of its own
	// for each, so a few hundred turn away a pirate's army.
	VaultGuard int
	// BasePlanets is how many planets a builder whose ambition is
	// planet bases makes, each to VaultLevel, when the game's page
	// gives no planet bases win (goals.Racing reads the win's own
	// planets and level).
	BasePlanets int
	// BaseTorpedoAt is the wealth (treasuries counted) a builder racing
	// for planet bases needs for each Genesis torpedo it buys: the
	// torpedo (25,000) and a float for the colonist trips and the first
	// hauls. At 100,000 each, a baron bought one a trip, and its third
	// planet came on day 5 alone, on day 9 beside two merchants.
	BaseTorpedoAt int
	// BaseShipFloat is the credits a builder racing for planet bases
	// keeps once every planet's first level is under way, to buy its
	// ship back if it is destroyed (goals/race.go raceFloat): about a
	// Taurean Mule's price.
	BaseShipFloat int
	// BaseHolds is the holds a builder racing for planet bases buys
	// before the race's torpedoes and products (goals.Shopping).
	BaseHolds int
	// BaseShare is the percent of the day's turns a builder racing for
	// planet bases gives its planets while short of the money they wait
	// on (goals.RaceShort); trading takes the rest.
	BaseShare int
	// BaseTrips is the colonist trips, and as many hauls, a builder
	// racing for planet bases makes a day at most, whatever its focus:
	// a trip is 10-15 turns, so the day's turns, not the count, end it.
	BaseTrips int
	// HuntFloat is the credits a Raid-10 hunter keeps aboard instead of
	// in its treasury, to buy fighters the day it finds prey.
	HuntFloat     int
	ColonistGoal  int // colonists (thousands) wanted on a planet: enough for a level 2 citadel
	ColonizeTrips int // trips from Terra a build day makes at most
	// Terra runs dry when the player and rivals all colonize
	// (world/terra.go). Dry within the last TerraEarly days, the
	// rival makes its colonist trips first thing, before the others
	// take them; dry on TerraScarce of the last 5 days, it makes
	// TerraScarceTrips a day at most, and its turns go to products and
	// trade.
	TerraEarly, TerraScarce, TerraScarceTrips int
	StashMin                                  int // credits worth a trip to the treasury
	// TreasuryCap is the most a rival keeps in its treasuries (0: no
	// limit, the default). The game pays 4% a night on any balance
	// (50,000,000 measured), and anything over a cap would ride aboard,
	// taxed at login and loot for a hunter: a player wouldn't, so
	// neither does a rival.
	TreasuryCap int
	// RestTurns is the turns a builder plays on a day it only waits on
	// a citadel (0: never rests). 0: resting at 100 left ~100 of a
	// Mule's 206 turns unplayed on a third of a baron's days.
	RestTurns     int
	StarShipSpare int // wealth kept beyond the Imperial StarShip's price before buying one
	// The builder's ISS stage (goals/transwarp.go): 0 turns it off,
	// leaving builders on the Taurean Mule as before.
	StarShipStage  int
	BeaconFighters int // fighters left at each TransWarp beacon
	JumpHops       int // fewest hops worth a jump (3 fuel ore a hop, one turn)
	// With the drive a builder grows its planets for what they make:
	// colonists (thousands) wanted on each, trips a day at most.
	ColonistGoalISS, ColonizeTripsISS int
	SellMin                           int // units of a planet's surplus product worth a trip to sell
	BuilderGear                       int // most fighters, and shields, a builder in the ISS stage buys with spare credits
	// Fortresses (goals/fortress.go). FortressAt is the treasuries
	// from which a non-builder takes its vault on to level 3, the
	// quasar cannon (a third of it when hunted; 0: never); CannonFuel
	// the fuel ore it keeps on a planet with a cannon (its landing shot
	// does the fuel ore × the atmospheric level / 100 damage, measured);
	// CannonAtmos, CannonSector and Military the levels it sets (the
	// sector level only while the fuel ore is at CannonFuel); ShieldAt
	// the treasuries from which a builder goes on to level 5 and leaves
	// its ship's shields there (0: never).
	FortressAt, CannonFuel, CannonAtmos, CannonSector, Military, ShieldAt int
	// CannonGuess is the damage a raider expects from a level 3
	// planet's cannon it has not yet seen fire; ReactLoss the tenths of
	// a fighter a planet fighter sent by its military reaction takes.
	CannonGuess, ReactLoss int
	// CitadelSleep 1: vault-minded rivals sleep in a citadel of level
	// 2 or more when one is in reach (goals/remain.go); 0: they park
	// or cloak as everyone else.
	CitadelSleep int

	// A realm (goals/realm.go): only rivals whose ambition is area of
	// control.
	ClaimFighters int // fighters left in each sector (never under 50, the area win's count)
	ClaimThick    int // fighters a Defend-5 warlord leaves in a sector of its realm that was hit (ClaimHits), where hunters pass
	ClaimHits     int // times a sector's fighters were destroyed from which its stack is thick (0: never)
	ClaimRefill   int // moves nearer a sector of the realm that lost its fighters counts, so a claim trip refills before it spreads
	ClaimShare    int // percent of spare credits a Hoard-5 warlord spends on its realm at a shop (at most all)
	ClaimTrip     int // sectors' worth of fighters that make a trip to the shop and out (any sector's worth in the evening)
	ClaimTrips    int // claim trips a day at most: a backstop only, as money and turns bound them
	ClaimTurns    int // turns a claim trip leaves above the trip to the StarDock
	ClaimEvening  int // turns above a claim trip's reserve and the way to the shop from which a warlord spends what it has left on fighters
	ClaimNight    int // turns, past the way to the shop, from which a warlord's last trip of the day buys fighters to sleep with
	ClaimKeep     int // fighters a Defend-5 warlord keeps aboard to fight past guards (at most a third of its ship's)
	ClaimLoad     int // most fighters a warlord wants its ship to carry: about a day's buying, so one shop trip takes it
	ConquerMax    int // most of another's toll fighters in a sector a warlord fights to take it (goals/conquer.go)
	RealmReserve  int // most fighters a threatened warlord keeps aboard to guard its ship at night (goals/realmsafe.go)
	RealmGuard    int // percent of the threat it knows of a warlord's night guards come to
	RealmBedHops  int // most moves to the sector of its realm a threatened warlord sleeps in (0: it parks as other traders do)
	RealmBedOpen  int // most neighbours of that sector the realm doesn't hold
	RealmDraw     int // credits in its treasuries from which a warlord draws them in the morning for fighters (0: never)
	RealmDrawTrip int // most turns to its treasury for that draw

	// Tolls (world/tolls.go): what others' toll fighters cost a trader,
	// and what a warlord's collect.
	TollTurn     int // credits a move is worth before a pair has said (a merchant's pairs pay 300-800)
	TollWeight   int // percent of a toll a trader of Hoard + Caution 10 counts it at (more for a hoarder or a cautious one)
	TollDetour   int // most moves a Caution-5 trader adds to a course to keep out of tolls
	TollReserve  int // most of its wealth, in thousandths (treasuries included), a trader keeps aboard for the tolls on its ways (goals/bank.go)
	TollFight    int // days a trader pays a toll stack before it fights it, if fighting costs less than that many days of its tolls (0: never; brain/breach.go)
	TollRealm    int // percent of the sectors seen held by others' toll fighters from which a trader prefers toll-free pairs (goals/pairs.go)
	TollRealmPct int // percent a toll counts at, on top of TollWeight, in such a realm: each toll also feeds the realm's owner
	PirateStacks int // fighters from which a hunter destroys the area leader's toll stacks rather than pay them (brain/breach.go)
	PirateLead   int // percent of the sectors a hunter has seen held by one owner's toll stacks from which it destroys them
	PirateMax    int // most guards in a leader's stack a hunter destroys: a thicker one costs more fighters than the area it takes
	PirateDay    int // toll stacks a hunter destroys a day at most
	CollectMin   int // least tolls in one sector worth a warlord's trip there
	CollectTrips int // collecting trips a day at most

	// Buying experience (goals/veteran.go): BuyExperience 1 lets a
	// trader race for the experience win by planet busts once its
	// riches cover the gap, when that costs less than the money win
	// needs; 0: it only trades. ExpSpare is the percent it keeps
	// beyond the gap's price; ExpTrips the bust trips a day at most;
	// ExpDraw the trips' worth a hunted rival draws from its treasury
	// at a time.
	BuyExperience, ExpSpare, ExpTrips, ExpDraw int
	// ExpLate is the percent of spare time a racer for experience keeps:
	// it buys once the days left at a day's busting cover no more than
	// the gap and this much more (goals/veteran.go expDue).
	ExpLate int
	// ExpThreat is the riches from which a racer that knows of a
	// hunter converts them as they come (goals/veteran.go): a pirate
	// takes a whole treasury, a kill a tenth of experience. 0: never.
	// ExpKeep is what it keeps back then: a ship and its holds, should
	// the hunter destroy it.
	ExpThreat, ExpKeep int

	// Hunting the experience leader (goals/leader.go, world/standing.go):
	// LeaderHunt is the score a ship gains as prey for leading the
	// experience race (0: leaders are prey like any other, and nobody
	// digs one out); LeaderNear the percent of the experience target
	// from which a leader is close to winning; SurgeExp the experience
	// gained between two days' rankings that marks a surge, BustAlign
	// the alignment lost that marks planet busts; PodFrom the
	// experience from which a destroyed ship's escape pod is worth a
	// chase; DigTurns the most turns a trip to dig a leader out of its
	// citadel may take.
	LeaderHunt, LeaderNear, SurgeExp, BustAlign, PodFrom, DigTurns int
	// BedGuard is the percent of its ship's fighters a hunted rival
	// leaves on the planet it sleeps on, for the night (taken back in
	// the morning): from level 2 they must all be destroyed before
	// anyone lands to evict it, and they fight harder there than
	// aboard (goals/remain.go).
	BedGuard int

	// Surviving hostile tables (world/scars.go, goals/survive.go,
	// goals/vaultsafe.go). ScarDays is how long a sector where the ship
	// died, or offensive fighters or mines hit it, stays danger;
	// StruckDays how long such a hit has the rival buy shields before
	// trading. ShakenDeaths ships lost within ShakenDays days make it
	// trade only the safest pair. VaultThreatAt is the treasury a known
	// raider makes worth guarding with VaultGuardShare percent of the
	// raider's fighters, spending at most VaultGuardSpend percent of all
	// its money and FortifyTurns turns a day on it; ArmedDays how long
	// the most fighters a trader was seen with is remembered.
	ScarDays, StruckDays, ShakenDeaths, ShakenDays                           int
	VaultThreatAt, VaultGuardShare, VaultGuardSpend, FortifyTurns, ArmedDays int

	// Outlaw 1: a hunter with no use for the commission keeps its
	// alignment below 0 on purpose (goals/outlaw.go), so it pays no
	// login tax; 0: it drifts good from the tax it pays.
	Outlaw int

	// Bounties 1: rivals buy alignment at the StarDock (goals/bounty.go):
	// a thief or outlaw places Underground contracts to go evil, a
	// builder after the commission posts police rewards; 0: they don't.
	Bounties int

	// The evil path (goals/evil.go): only rivals whose persona is Evil.
	StealExp    int // experience a Boldness-5 thief wants before it steals (bolder: less)
	StealDiv    int // a Boldness-5 thief steals experience/StealDiv holds at a time (bolder: more)
	StealMin    int // fewest holds worth a steal
	StealHolds  int // holds a thief's ship has before it busts planets or steals
	StealShare  int // percent of a steal day's turns spent stealing, at Villainy 10 (scaled by Villainy)
	StealBusts  int // busts a Boldness-5 thief takes in a day before it stops stealing
	BustReserve int // credits a Hoard-5 thief keeps when it buys Genesis torpedoes to bust

	// Exploring: what an unvisited sector promises, and a move's cost.
	WorthPair, WorthPort, WorthUnknown, WorthEmpty, WorthMult, WorthStep int
}

// Default is what rivals play by.
var Default = Knobs{
	MaxTries: 3, PairsWanted: 3, ExploreMoves: 30, RetryAfter: 3,
	ReportsPerChoice: 6, PickWithin: 10, SwitchGain: 30, ExploreBelow: 11, Haggle: 2, PortFloor: 30,
	MinBuy: 5, GearShare: 2, ShieldFloor: 300, FleeMargin: 50, FerrengiFight: 16,
	UpgradeGain: 13, ScoreHolds: 60, UpgradeReserve: 20000, PodReserve: 2000, SpecsWorthAt: 30000,
	ScoutAt: 10000, ScoutTurns: 60, RichScout: 100000,
	ProbesKept: 3, ProbesPerHunt: 2, OutfitSpare: 20000,
	KeepAboard: 10000, BankTurns: 10,
	ShopTrips: 3, ShipyardTrips: 2, OutfitTrips: 1, BankTrips: 1,
	ThreatDays: 3, GrudgeDays: 10,
	ArmedFrom: 400, WarshipAttack: 1500, WrongedThreat: 1000, ParkSlack: 8, GuardDays: 2, WaryFrom: 7, ParkTable: 4,
	ParkHops: 3, ParkHopCredits: 100000, ParkHopsMax: 8, TableFighters: 100, GuardShops: 2, GuardLate: 100, Pickets: 1,
	WarFighters: 2000, HuntFrom: 500, HuntPerRaid: 6, HuntProbes: 20, ProbeSpend: 30, ProwlProbed: 3, HuntAge: 0,
	HuntMargin: 15, GuardMargin: 30, HuntRounds: 6, HuntKeep: 50, ProwlTurns: 60, HuntGrudge: 50, HuntRest: 7, HuntArmy: 2500, ArmTrip: 80,
	PlanetRaidFrom: 3, PlanetLoss: 31, ShieldLoss: 20, PlanetMargin: 13, PlanetHope: 400000, PlanetTurns: 40, PlanetTrips: 2, PlanetRetry: 2, PlanetClaim: 6,
	PhotonWar: 16, PhotonWalled: 2, HuntEvil: 60, PhotonsKept: 1, PhotonFrom: 150000, CloakAboard: 400000, CloakQuiet: 2000000, CloakLapse: 10, RichFighters: 2500, TrickleGuards: 20, MineHit: 10,
	AmbitionDays: 5, AmbitionHold: 5, AmbitionMargin: 30, AmbitionTilt: 25, ExploreFocus: 200, SpoilFrom: 67, SpoilShare: 33,
	GenesisAt: 150000, VaultAt: 300000, VaultLevel: 2, VaultTurns: 60, VaultGuard: 600, BasePlanets: 3, BaseTorpedoAt: 35000, BaseShipFloat: 60000, BaseHolds: 60, BaseShare: 50, BaseTrips: 30, HuntFloat: 600000, Outlaw: 1, Bounties: 1, BuyExperience: 1, ExpSpare: 3, ExpTrips: 60, ExpDraw: 5, ExpLate: 25, ExpThreat: 3000000, ExpKeep: 200000, ColonistGoal: 1100, ColonizeTrips: 6, TerraEarly: 3, TerraScarce: 3, TerraScarceTrips: 2, StashMin: 50000, TreasuryCap: 0, RestTurns: 0,
	LeaderHunt: 200, LeaderNear: 60, SurgeExp: 1500, BustAlign: 200, PodFrom: 3000, DigTurns: 60, BedGuard: 100,
	ScarDays: 10, StruckDays: 3, ShakenDeaths: 2, ShakenDays: 3,
	VaultThreatAt: 1000000, VaultGuardShare: 150, VaultGuardSpend: 40, FortifyTurns: 150, ArmedDays: 30,
	StarShipSpare: 300000, StarShipStage: 1, BeaconFighters: 10, JumpHops: 3,
	ColonistGoalISS: 3000, ColonizeTripsISS: 12, SellMin: 100, BuilderGear: 600, CitadelSleep: 1,
	FortressAt: 1500000, CannonFuel: 6000, CannonAtmos: 100, CannonSector: 10, Military: 0, ShieldAt: 10000000,
	CannonGuess: 5000, ReactLoss: 21,
	ClaimFighters: 50, ClaimThick: 110, ClaimHits: 2, ClaimRefill: 8, ClaimShare: 100, ClaimTrip: 16, ClaimTrips: 10, ClaimTurns: 15, ClaimEvening: 40, ClaimNight: 12, ClaimKeep: 250, ClaimLoad: 3000, ConquerMax: 200,
	RealmReserve: 2000, RealmGuard: 50, RealmBedHops: 4, RealmBedOpen: 1, RealmDraw: 50000, RealmDrawTrip: 15,
	TollTurn: 400, TollWeight: 100, TollDetour: 4, TollReserve: 50, TollFight: 3, TollRealm: 30, TollRealmPct: 300, PirateStacks: 2000, PirateLead: 30, PirateMax: 100, PirateDay: 2, CollectMin: 2000, CollectTrips: 2,
	StealExp: 1000, StealDiv: 20, StealMin: 10, StealHolds: 50, StealShare: 8, StealBusts: 2, BustReserve: 100000,
	WorthPair: 8, WorthPort: 4, WorthUnknown: 2, WorthEmpty: 1, WorthMult: 3, WorthStep: 1,
}

// K is the knobs in use. Only tests change it, before any rival plays.
var K = Default

// Set overrides the knobs named in a JSON object; the rest keep their
// defaults. Unknown names are an error, so a typo can't pass unnoticed.
func Set(js string) error {
	k := Default
	dec := json.NewDecoder(stringsReader(js))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&k); err != nil {
		return fmt.Errorf("knobs: %w", err)
	}
	K = k
	return nil
}
