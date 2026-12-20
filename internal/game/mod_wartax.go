package game

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// The Ferrengi War Tax is twvault's own add-on, not a period one. 1.03d's
// login tax is "to help support the Federation's struggle against the
// Ferrengi", so it ends when that struggle is won: each night, once
// Ferrengal no longer belongs to the Ferrengi (captured, or destroyed),
// the tax goes to 0 for good and the daily log says who took it. That
// gives good traders a reason to take the Ferrengi homeworld.
//
// The step patches the program's tax (fixes.SetLoginTax), as the
// login_tax setting does, between sessions, so a session's recording
// starts from the program it ran.
func init() {
	mods = append(mods, Mod{
		ID: "wartax", Name: "Ferrengi War Tax", Author: "twvault", Year: 2026,
		Desc:  "Ends the login tax for good once Ferrengal, the Ferrengi homeworld, is taken or destroyed.",
		Daily: []ModStep{{Host: endWarTax}},
		Games: []string{"1.03d"},
	})
}

const (
	// ferrengal is Ferrengal's planet record: BIGBANG writes it second,
	// after Terra (TWDATA.DAT record 1553).
	ferrengal = 2
	// ferrengiOwner is the owner number of the Ferrengi's planets and
	// fighters.
	ferrengiOwner = -1
	newsFile      = "TWOPENG.DAT" // the daily log, as AppendHistory writes it
)

// endWarTax ends the tax once Ferrengal has fallen. A game already
// untaxed is left alone, so the news is told once.
func endWarTax(gameDir string) error {
	b, err := os.ReadFile(filepath.Join(gameDir, twdata.DataFile))
	if err != nil {
		return err
	}
	at := ferrengalAt()
	if len(b) < at+twdata.RecordSize {
		return fmt.Errorf("%s: no planet record %d", twdata.DataFile, ferrengal)
	}
	rec := b[at : at+twdata.RecordSize]
	owner := twdata.Int16(rec, twdata.PlanetOwner)
	name := twdata.PString(rec[twdata.PlanetName:])
	if name == "Ferrengal" && owner == ferrengiOwner {
		return nil
	}
	tax, err := fixes.ReadLoginTax(gameDir)
	if err != nil || tax == 0 {
		return err
	}
	if err := fixes.SetLoginTax(gameDir, 0); err != nil {
		return err
	}
	return appendNews(gameDir, warTaxNews(gameDir, name, owner))
}

func ferrengalAt() int { return (1551 + ferrengal) * twdata.RecordSize }

// warTaxNews is the daily log's line: who took Ferrengal, if a trader
// or corporation holds it, else that it is gone.
func warTaxNews(gameDir, name string, owner int) string {
	end := "~5. The Federation ends its war tax!"
	if name != "Ferrengal" {
		return "~dFerrengal~5 is no more" + end
	}
	o := twdata.OwnerOf(owner)
	switch {
	case o.Player > 0:
		if p, err := twdata.Players.Read(gameDir, o.Player); err == nil && p.Name != "" {
			return "~dFerrengal~5 has fallen to ~1" + p.Name + end
		}
	case o.Corp > 0:
		return fmt.Sprintf("~dFerrengal~5 has fallen to Corp ~2%d%s", o.Corp, end)
	}
	return "~dFerrengal~5 has fallen" + end
}

// appendNews adds a line to the daily log, as the game's text file
// writes them.
func appendNews(gameDir, line string) error {
	f, err := os.OpenFile(filepath.Join(gameDir, newsFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line + "\r\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
