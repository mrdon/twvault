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
	FleeMargin int // flee a Ferrengi when shields exceed twice the fighters by this; -1: always surrender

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

	// The Strategist and ambitions (brain/strategist.go, brain/ambition.go).
	AmbitionDays   int // days between reconsidering the ambition
	AmbitionHold   int // added to the current ambition's score when reconsidering: commitment
	AmbitionMargin int // percent another ambition must score above the held one to replace it
	AmbitionTilt   int // percent added to the scores of the foci an ambition leans toward
	ExploreFocus   int // percent of the usual exploring an explore-focus day does

	// Hunting (goals/hunt.go, goals/war.go): only rivals whose persona
	// Hunts.
	WarFighters int // fighters an attack is credited with at most when ships are compared
	HuntFrom    int // fighters aboard before a hunter goes hunting
	HuntPerRaid int // percent of the day's turns hunted, per point of Raid
	HuntProbes  int // ether probes a hunter carries
	HuntAge     int // days a sighting is worth chasing (0: today only; every trader plays daily, so older ones have moved)
	HuntMargin  int // tenths: fighters taken against a ship's estimated defence
	GuardMargin int // tenths: fighters taken against guards (they fight hard)
	HuntRounds  int // attacks on one ship before breaking off
	HuntKeep    int // fighters a hunter never sends: it is not left defenceless
	ProwlTurns  int // turns a day spent looking for prey
	HuntGrudge  int // the score a grudge's weight adds to a target
	HuntArmy    int // fighters a Raid-10 hunter arms up to (less for less Raid)
	HuntRest    int // days a trader whose ship the rival destroyed is left alone

	// Exploring: what an unvisited sector promises, and a move's cost.
	WorthPair, WorthPort, WorthUnknown, WorthEmpty, WorthMult, WorthStep int
}

// Default is what rivals play by.
var Default = Knobs{
	MaxTries: 3, PairsWanted: 3, ExploreMoves: 30, RetryAfter: 3,
	ReportsPerChoice: 6, PickWithin: 10, SwitchGain: 30, ExploreBelow: 8, Haggle: 2, PortFloor: 30,
	MinBuy: 5, GearShare: 2, ShieldFloor: 300, FleeMargin: 50,
	UpgradeGain: 13, ScoreHolds: 60, UpgradeReserve: 20000, PodReserve: 2000, SpecsWorthAt: 30000,
	ScoutAt: 10000, ScoutTurns: 60, RichScout: 100000,
	ProbesKept: 3, ProbesPerHunt: 2, OutfitSpare: 20000,
	KeepAboard: 10000, BankTurns: 10,
	ShopTrips: 3, ShipyardTrips: 2, OutfitTrips: 1, BankTrips: 1,
	ThreatDays: 3, GrudgeDays: 10,
	ArmedFrom: 400, WarshipAttack: 1500, WrongedThreat: 1000, ParkSlack: 8, GuardDays: 2, WaryFrom: 7,
	WarFighters: 2000, HuntFrom: 500, HuntPerRaid: 6, HuntProbes: 4, HuntAge: 0,
	HuntMargin: 15, GuardMargin: 30, HuntRounds: 6, HuntKeep: 50, ProwlTurns: 60, HuntGrudge: 50, HuntRest: 3, HuntArmy: 2500,
	AmbitionDays: 5, AmbitionHold: 5, AmbitionMargin: 30, AmbitionTilt: 25, ExploreFocus: 200,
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
