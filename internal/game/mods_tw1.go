package game

import (
	"net/url"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// The add-ons sysops ran on TradeWars 2002 1.03 and 1.03d, from The Cave
// BBS's TW2002 file area (cd.textfiles.com/cavebbsfiles/tw2002). They
// read and write the game's data files directly (layouts: Jason Boyd's
// TWFILES2.TXT), so they only fit the 1.03 format. Each is the
// unregistered shareware copy, nags and all.
//
// Most take the game's data path as their first argument: the game
// directory is C:\ (David Proper's programs add the trailing \ if it's
// missing). The rest work in the current directory, which is the game's.

var tw1ModGames = []string{"1.03", "1.03d"}

// Mods that rewrite the Ferrengi records (FERRENGI.DAT) fight over them.
const (
	modRomulan  = "romulan"
	modHooman   = "hooman"
	modHoomLite = "hoomlite"
)

var mods = []Mod{
	{
		ID: "roamsd", Name: "Roaming StarDock", Author: "David Proper", Year: 1993,
		Desc:     "Moves the StarDock to a random sector outside FedSpace every night.",
		URL:      caveURL("roamsd.zip"),
		Archives: []Archive{modZip("roamsd.zip", "005bdacf6134454b1c11ab6b98c9de1af9e464554409d4e25f2ec157cd415933")},
		Files:    []string{"ROAMSD.EXE", "ROAMSD.DOC"},
		Daily:    []ModStep{{Step: Step{Exe: "ROAMSD.EXE", Tail: ` C:\`}}},
	},
	{
		ID: "twbank", Name: "Galactic Bank Interest", Author: "David Proper", Year: 1992,
		Desc: "Pays 1-5% interest a day on Galactic Bank accounts.",
		URL:  caveURL("twbank1.arj"),
		// The original is an ARJ archive (twbank1.arj), which Go can't
		// unpack: its program and docs are kept as they are.
		Archives: []Archive{{File: "tw2002/mods/twbank1", Files: []string{"BANK.EXE", "BANK.DOC"}}},
		Files:    []string{"BANK.EXE", "BANK.DOC"},
		Daily:    []ModStep{{Step: Step{Exe: "BANK.EXE", Tail: " 1 5"}, Needs: twdata.BankFile}},
	},
	{
		ID: "fedfite", Name: "Federation Fighters", Author: "Jerry Woody", Year: 1993,
		Desc:     "Sprinkles up to 200 Federation toll fighters into a random empty sector every night.",
		URL:      caveURL("fedfite1.zip"),
		Archives: []Archive{modZip("fedfite1.zip", "03b3fd28f6e4d9d8d72afd8e69e8d507a70b7ca15831f3a17cdcc86090e78a89")},
		Files:    []string{"FEDFITE.EXE", "SYSOP.DOC"},
		Daily:    []ModStep{{Step: Step{Exe: "FEDFITE.EXE", Tail: " T:1 M:200"}}},
	},
	{
		ID: "portdef", Name: "Port Defenders", Author: "Jerry Woody", Year: 1993,
		Desc:     "Puts up to 300 toll fighters belonging to a port around a random port every night.",
		URL:      caveURL("portdef1.zip"),
		Archives: []Archive{modZip("portdef1.zip", "8e57ca0184f0e3f2e3ccfdd04729d09bf47e2b5a667a272c3f794a61fe9d1557")},
		Files:    []string{"PORTDEF.EXE"},
		Daily:    []ModStep{{Step: Step{Exe: "PORTDEF.EXE", Tail: " M:300"}}},
	},
	{
		ID: "rogue", Name: "Rogue Mercenaries", Author: "David Proper", Year: 1992,
		Desc:     "Places 1-1000 rogue mercenary fighters in a random sector every night, with a bounty for clearing them.",
		URL:      caveURL("roguef10.zip"),
		Archives: []Archive{modZip("roguef10.zip", "dc4acf93b6cb3a101d99e3669a01498b010194c4b1ecba0c350a51a6cdff9d8a")},
		Files:    []string{"ROGUE.EXE", "ROGUE.DOC"},
		Daily:    []ModStep{{Step: Step{Exe: "ROGUE.EXE", Tail: ` C:\ 1 1000`}}},
	},
	{
		ID: "rmsg", Name: "Random Message", Author: "Jerry Woody", Year: 1993,
		Desc:     "Sends a trader a random message from the Federation and one from the Ferrengi every night.",
		URL:      caveURL("rmsg1.zip"),
		Archives: []Archive{modZip("rmsg1.zip", "c869d0223508ed28e77925a06e95a5716e34dff42e93526ac3c0acc1b1e4a035")},
		Files:    []string{"RMSG.EXE", "MSGEDIT.EXE", "FED.MSG", "FERENGI.MSG", "SYSOP.DOC"},
		Daily: []ModStep{
			{Step: Step{Exe: "RMSG.EXE", Tail: " F:1 I:FED.MSG"}},
			{Step: Step{Exe: "RMSG.EXE", Tail: " F:-1 I:FERENGI.MSG"}},
		},
	},
	{
		ID: "warpfail", Name: "Warp Fail", Author: "David Proper", Year: 1992,
		Desc: "A wandering black hole: cuts every warp out of a random sector each night, restoring the last one's.",
		URL:  caveURL("warpfail.arj"),
		// The original is an ARJ archive (warpfail.arj): see twbank.
		Archives: []Archive{{File: "tw2002/mods/warpfail", Files: []string{"WARPFAIL.EXE", "WARPFAIL.DOC"}}},
		Files:    []string{"WARPFAIL.EXE", "WARPFAIL.DOC"},
		Daily:    []ModStep{{Step: Step{Exe: "WARPFAIL.EXE"}}},
	},
	{
		ID: "crystal", Name: "The Crystalline Entity", Author: "David Proper", Year: 1993,
		Desc:     "The entity from Star Trek visits a random sector each night and eats half the colonists of any planet there.",
		URL:      caveURL("crystl10.zip"),
		Archives: []Archive{modZip("crystl10.zip", "21954c9629f8ceba2608da3f7cc65ec92773b11d25bf6430ca2ed580ebf6233c")},
		Files:    []string{"CRYSTAL.EXE", "CRYSTAL.DOC"},
		Daily:    []ModStep{{Step: Step{Exe: "CRYSTAL.EXE", Tail: ` C:\ 50`}}},
	},
	{
		ID: "meteor", Name: "Meteor Showers", Author: "David Proper", Year: 1993,
		Desc:     "A meteor shower hits a random sector each night, killing colonists on its planets but leaving ore.",
		URL:      caveURL("meteor.zip"),
		Archives: []Archive{modZip("meteor.zip", "4382c2e4be33798a9e12c88260e936ef3ed8ec66f5302bea518916edc652dc48")},
		Files:    []string{"METEOR.EXE", "METEOR.DOC"},
		Daily:    []ModStep{{Step: Step{Exe: "METEOR.EXE", Tail: ` C:\`}}},
	},
	{
		ID: "restock", Name: "Port Restocker", Author: "Jim Harding", Year: 1993,
		Desc:     "Restocks every port each 14 days, when evil traders' busts are cleared, to blunt the sell-steal cycle.",
		URL:      caveURL("twrstk10.zip"),
		Archives: []Archive{modZip("twrstk10.zip", "ccc21b93fa0dc8e121996158b27f6e3b555ebfec88a07e80a22ff5412f1685d4")},
		Files:    []string{"RESTOCK.EXE", "RESTOCK.DOC"},
		Daily:    []ModStep{{Step: Step{Exe: "RESTOCK.EXE"}}},
	},
	{
		ID: modRomulan, Name: "Romulan", Author: "William Counts", Year: 1993,
		Desc:      "Turns the 40th Ferrengi into a vicious Romulan warship with random location, mode and grudges.",
		URL:       caveURL("romulan2.zip"),
		Archives:  []Archive{modZip("romulan2.zip", "d8aebb38be00fcecbc930bfdcee2285180060ef2cf771d6121f2019e7a45c0aa")},
		Files:     []string{"ROMULAN.EXE", "SYSOP.DOC"},
		Daily:     []ModStep{{Step: Step{Exe: "ROMULAN.EXE"}}},
		Conflicts: []string{modHooman, modHoomLite},
	},
	{
		ID: modHooman, Name: "HooMan! (all Ferrengi)", Author: "Patrick Powers", Year: 1993,
		Desc:      "Rebuilds every Ferrengi with random location, mode and grudges, and makes three near-invincible ones.",
		URL:       caveURL("hooman!2.zip"),
		Archives:  []Archive{hoomanZip},
		Files:     []string{"HOOM_ALL.EXE", "FERRVIEW.EXE", "HOOMAN!.TXT"},
		Daily:     []ModStep{{Step: Step{Exe: "HOOM_ALL.EXE"}}},
		Conflicts: []string{modRomulan, modHoomLite},
	},
	{
		ID: modHoomLite, Name: "HooMan! Lite", Author: "Patrick Powers", Year: 1993,
		Desc:      "Randomizes the existing Ferrengi's location, mode and grudges, and makes three near-invincible ones.",
		URL:       caveURL("hooman!2.zip"),
		Archives:  []Archive{hoomanZip},
		Files:     []string{"HOOMLITE.EXE", "FERRVIEW.EXE", "HOOMAN!.TXT"},
		Daily:     []ModStep{{Step: Step{Exe: "HOOMLITE.EXE"}}},
		Conflicts: []string{modRomulan, modHooman},
	},
	{
		ID: "events", Name: "TW Events", Author: "Brandon Bannerman", Year: 1993,
		Desc:     "Random universe events, checked each night and after each session (14 built in, e.g. free tech samples).",
		URL:      caveURL("tweve045.zip"),
		Archives: []Archive{modZip("tweve045.zip", "c57a5d00afce5350d807b34bba04dfa976b5dcc2f0a27447107a4f53a5f97dd2")},
		Files:    []string{"EVINSTAL.EXE", "EVENTS.DOC"},
		// The installer writes EVENTS.EXE and deletes itself.
		Install: []Step{{Exe: "EVINSTAL.EXE", Answers: []Answer{{"Proceed (Y/N)?", "Y"}}}},
		// Unregistered, it pauses ten seconds on its terms each run.
		Daily:        []ModStep{{Step: Step{Exe: "EVENTS.EXE", Tail: " DAILY", Waits: eventsNag}}},
		AfterSession: []ModStep{{Step: Step{Exe: "EVENTS.EXE", Tail: " RUNTIME", Waits: eventsNag}}},
	},
	{
		ID: "missions", Name: "TW Missions", Author: "Brandon Bannerman", Year: 1993,
		Desc:     "Assigns traders missions (search and destroy, escort...) by message, with rewards, and checks them after each session.",
		URL:      caveURL("twmis085.zip"),
		Archives: []Archive{modZip("twmis085.zip", "da04c0e000de717dc68bbba010509e65e07e88e7c025094a4addfd7271239a73")},
		Files:    []string{"MISSIONS.EXE", "*.MDF", "MISSIONS.DOC"},
		Daily:    []ModStep{{Step: Step{Exe: "MISSIONS.EXE", Tail: " DAILY"}}},
		// Run bare it checks whether the missions have been done.
		AfterSession: []ModStep{{Step: Step{Exe: "MISSIONS.EXE"}}},
	},
}

// eventsNag is TW Events' shareware pause, skipped: an unregistered copy
// waits ten seconds on its terms screen each run, and nobody reads it.
var eventsNag = []Wait{{Prompt: "Pausing for ten seconds", For: 10 * time.Second}}

var hoomanZip = modZip("hooman!2.zip", "4cdda1afea35dbb6b7837158d8df0f0df561bcffe5aba664e6a6651f5ccce484")

// caveURL is where a mod's original archive is on textfiles.com's copy
// of The Cave BBS.
func caveURL(file string) string {
	return "http://cd.textfiles.com/cavebbsfiles/tw2002/" + url.PathEscape(file)
}

func modZip(file, sha string) Archive {
	return Archive{File: "tw2002/mods/" + file, SHA256: sha}
}

func init() {
	for i := range mods {
		mods[i].Games = tw1ModGames
	}
}
