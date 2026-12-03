package game

import "strings"

// TradeWars 2002 releases before v3: 0.98, 1.01, the unpatched 1.03 and
// the v2 "wide beta" series (1993-96). 1.03d lives in version.go.

func init() {
	for _, v := range pre3Versions() {
		versions[v.ID] = v
	}
}

// tw1Archive is a v0.9x/1.0x distribution: TWSUPP (ANSI screens), TWDATA
// (data) and TWPGM (programs) self-extractors inside the archive.
func tw1Archive(file, sum string) Archive {
	return Archive{File: "tw2002/" + file, SHA256: sum, Nested: []string{"TWSUPP.EXE", "TWDATA.EXE", "TWPGM.EXE"}}
}

// The original 1.03 release, an LHA self-extractor of 07-16-91 (the
// 2002V103.ZIP on most BBSes is an 08-04-92 recompression of the same
// files).
var tw103Archive = tw1Archive("2002V103.EXE", "2d86670a49f683d23be5ea6b9d3c79678fcc8edf1818d4d1706cdb54912f8d43")

func pre3Versions() []Version {
	vs := []Version{
		{
			// 0.98 keeps the programs in the BBS directory and its data in
			// a hard-coded .\TRADEWAR subdirectory. It predates DOOR.SYS
			// support, so it is run as a QuickBBS door (DORINFO1.DEF).
			ID:     "0.98",
			Name:   "TradeWars 2002 v0.98",
			Year:   1990, // TWPGM.EXE 12-02-90
			Author: martech,
			Archives: []Archive{func() Archive {
				a := tw1Archive("2002V098.ZIP", "ee4a14e0ffe7431348a7bdd657597a785bcb836ed64b10068005b63536933fe8")
				a.Into = map[string]string{"TWSUPP.EXE": "TRADEWAR", "TWDATA.EXE": "TRADEWAR"}
				return a
			}()},
			Exe:        "TW2002.EXE",
			Tail:       " -QBBS",
			DropFile:   DropDorinfo,
			Setup:      []Step{{Exe: "BIGBANG.EXE", Tail: " -LOCL"}},
			SetupCheck: "TRADEWAR/TWDATA.DAT",
			Daily:      []Step{{Exe: "EXTERN.EXE", Tail: " -LOCL"}},
			Tools:      tw1Tools,
		},
		tw1Version("1.01", 1991, tw1Archive("2002V101.EXE", "36d1588a8082d96313e27d391f9c12425dc6073dcc1eea8610246829e2925247")), // TWPGM.EXE 06-22-91
		tw1Version("1.03", 1991, tw103Archive), // 07-16-91
	}
	for _, b := range []struct {
		id, file, sha string
		wrapper       string
		year          int // of TWPGM.EXE (or the inner archive)
	}{
		{"2b1", "TW2002V2.ZIP", "a9be9b1f544fffdbaf82c5d9115c31ee33e6a4230cb0728c4a0694164bd9917b", "", 1993},
		{"2b2", "2002V2B2.ZIP", "2146ad194dbe8995f8cc5a2212b9371e34909d80a0c7b32ff5d54b0c97f2a9fe", "", 1993},
		{"2b3", "2002V2B3.EXE", "4cc6d92f349d5be6db8d622b60e1da7f7aba1c39fc5de46b3bac49fd6831703a", "", 1993},
		{"2b4", "2002V2B4.ZIP", "559eeee120ec76feac92687f47161903ac2c9344197e16c89c9ecd295f99de5a", "2002V2B4.EXE", 1994},
		{"2b5", "2002V2B5.ZIP", "e78404009cff695ca8a2fbd9c289fe6987fd2907754fd18a489b853c2d9500a2", "", 1994},
		{"2b6", "2002V2B6.ZIP", "7d907b1b0b31e9de8368274426dff4a14c45f24a2688e07ecb99f215fa81b757", "TWBETA6.EXE", 1995},
		{"2b7", "2002V2B7.ZIP", "e233c2c697852938f8d45a23f3cfa48bbff6115d24e3f61ad9197d285054ba84", "", 1995},
		{"2b8", "2002V2B8.ZIP", "674e2f038b840c31aae2ad1bfd3e84005e8262760fd9bcc723250312cb881472", "", 1995},
		{"2ba", "2002V2BA.ZIP", "d59fad2909fa81174ece3f732177781051c2dfa565e1413e8773a079f5ec19ce", "", 1996},
	} {
		v := v2Version(b.id, b.file, b.sha, b.wrapper)
		v.Year = b.year
		vs = append(vs, v)
	}
	// The only copy of wide beta 1 is a warez group's repack: the Martech
	// files plus the group's own programs, installed as the repack shipped
	// them. tw never runs those; they are offered as tools for a sysop who
	// wants to look at them.
	for i := range vs {
		if vs[i].ID == "2b1" {
			vs[i].Tools = append(append([]Tool{}, v2Tools...), wb1Extras...)
		}
	}
	// Wide beta A patch 1 (09-01-96): a new TW2002.EXE/OVR over 2ba.
	p1 := v2Version("2ba", "2002V2BA.ZIP", "d59fad2909fa81174ece3f732177781051c2dfa565e1413e8773a079f5ec19ce", "")
	p1.ID, p1.Name, p1.Year = "2ba-p1", "TradeWars 2002 v2.0 wide beta A patch 1", 1996
	p1.Archives = append(p1.Archives, Archive{File: "tw2002/2002BAP1.ZIP", SHA256: "d63c7d149a85e1a9a0db72bea794cdf35bcfd82a10a3fb17e4b1027fdb850c27"})
	return append(vs, p1)
}

// tw1Version is a 1.0x release, set up like 1.03d.
func tw1Version(id string, year int, a Archive) Version {
	return Version{
		ID:         id,
		Name:       "TradeWars 2002 v" + id,
		Year:       year,
		Author:     martech,
		Archives:   []Archive{a},
		Exe:        "TW2002.EXE",
		Tail:       " -DOOR",
		Setup:      []Step{{Exe: "BIGBANG.EXE", Tail: " -LOCL"}},
		SetupCheck: "TWDATA.DAT",
		Daily:      []Step{{Exe: "EXTERN.EXE", Tail: " -LOCL"}},
		Tools:      tw1Tools,
		StaleRAM:   tw1StaleRAM,
	}
}

// v2Version describes a v2 wide beta. The distribution holds TWSUPP.EXE
// (ANSI screens, unpacked into ANSI\ as TWINSTAL.BAT does) and TWPGM.EXE
// (programs), sometimes wrapped in one more self-extracting archive.
//
// v2 drops the -DOOR style switches: each node's drop-file type, path and
// serial port come from TWNODE.DAT, selected with TWNODE=n on the command
// line. BIGBANG's universe settings editor has no unattended mode, so tw
// answers its single "Z = GO" prompt (accepting the unregistered defaults).
//
// v2 has v3's node table, and two players on nodes 1 and 2 can play
// together, but Multinode stays off: the betas never lock their data
// files (they open, read or write, and close), so concurrent players
// overwrite each other's changes. In a test of wide beta A, two players
// who met in a sector lost each other's ships there for good; in wide
// beta 1 only one of them saw the other.
func v2Version(id, file, sha, wrapper string) Version {
	nested := []string{"TWSUPP.EXE", "TWPGM.EXE"}
	nodeSize := v2NodeSize
	if id == "2ba" {
		nodeSize = v2ANodeSize
	}
	if wrapper != "" {
		nested = append([]string{wrapper}, nested...)
	}
	return Version{
		ID:     id,
		Name:   "TradeWars 2002 v2.0 wide beta " + strings.ToUpper(id[2:]),
		Author: martech, // the betas' docs: "by Gary Martin and MaryAnn Martin"
		Archives: []Archive{{
			File:   "tw2002/" + file,
			SHA256: sha,
			Nested: nested,
			Into:   map[string]string{"TWSUPP.EXE": "ANSI"},
		}},
		Exe:  "TW2002.EXE",
		Tail: " TWNODE={node}",
		Setup: []Step{{
			Exe:     "BIGBANG.EXE",
			Answers: []Answer{{Prompt: "Z = GO", Keys: "Z\r"}},
		}},
		SetupCheck: "TWSECT.DAT",
		Daily:      []Step{{Exe: "EXTERN.EXE"}},
		Configure:  v2Configure,
		BeforeRun:  v2NodeSetup(nodeSize),
		Tools:      v2Tools,
	}
}

// v2Tools are the v2 betas' sysop programs; TEDIT also edits the node
// setup tw writes into TWNODE.DAT (tw rewrites a node's record before
// each session).
var v2Tools = []Tool{
	{Key: "edit", Name: "TEDIT game editor", Exe: "TEDIT.EXE", Interactive: true},
	{Key: "maint", Name: "EXTERN daily maintenance", Exe: "EXTERN.EXE"},
	{Key: "reset", Name: "BIGBANG new universe", Exe: "BIGBANG.EXE", Interactive: true, Destructive: true},
}

// wb1Extras are the programs the warez group added to its wide beta 1
// repack (archives/README.md), dated by their zip entries.
var wb1Extras = []Tool{
	{Key: "twcrack", Name: "TWCRACK.COM (warez group extra, 1994)", Exe: "TWCRACK.COM", Interactive: true},
	{Key: "fixbb", Name: "FIXBB.COM (warez group extra, 1994)", Exe: "FIXBB.COM", Interactive: true},
	{Key: "top", Name: "TOP.COM (warez group extra, 1993)", Exe: "TOP.COM", Interactive: true},
	{Key: "the", Name: "THE.EXE (warez group extra, 1994)", Exe: "THE.EXE", Interactive: true},
	{Key: "living", Name: "LIVING.COM (warez group extra, 1994)", Exe: "LIVING.COM", Interactive: true},
}
