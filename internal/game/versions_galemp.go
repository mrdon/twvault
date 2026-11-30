package game

// Galactic Empire 6.2 ('Weird Al' Walker and Gerald Albion, 1997) is a
// Turbo Pascal space conquest door that requires a FOSSIL driver. It
// creates its data files and a new galaxy on first run and resets itself
// at the end of each month, so it needs no setup or maintenance steps.
// "-N1" picks DORINFO1.DEF from the current directory. It claims to be
// multi-node aware, but is run single-node here.
func init() {
	versions["galemp-6.2"] = Version{
		ID:     "galemp-6.2",
		Name:   "Galactic Empire v6.2",
		Year:   1997, // G.EXE 10-06-97
		Author: "A. Walker & G. Albion",
		Archives: []Archive{{
			File:   "galactic-empire/GALEMP62.ZIP",
			SHA256: "be4a37515dc194c0ad329510696c20e5c86bd277d5da4cfb4fee3797ff4fd808",
		}},
		Exe:           "G.EXE",
		Tail:          " -N1",
		IO:            IOFossil,
		DropFile:      DropDorinfo,
		DropInGameDir: true,
		Tools: []Tool{
			{Key: "gems", Name: "GI add-on module (GEM) installer", Exe: "GI.EXE", Interactive: true},
		},
	}
}
