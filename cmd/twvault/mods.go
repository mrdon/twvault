package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/mrdon/twvault/internal/game"
)

// listMods prints the sysop add-ons for --list.
func listMods() {
	fmt.Println("\nSysop add-ons (--mods):")
	for _, m := range game.AllMods() {
		var notes []string
		notes = append(notes, m.Hooks())
		if len(m.Conflicts) > 0 {
			notes = append(notes, "not with "+strings.Join(m.Conflicts, ", "))
		}
		if m.Destructive {
			notes = append(notes, "DESTRUCTIVE")
		}
		fmt.Printf("%-14s %-44s %4d  %s\n", m.ID, m.Name, m.Year, m.Author)
		fmt.Printf("%-14s %s (%s; %s)\n", "", m.Desc, strings.Join(notes, "; "), strings.Join(m.Games, ", "))
	}
}

// setMods enables the comma-separated mods on s's game ("none": none),
// or with ids empty reports the game's mods.
func setMods(s *game.Session, ids string) error {
	status := func(msg string) { fmt.Fprintln(os.Stderr, msg) }
	if ids != "" {
		var list []string
		for _, id := range strings.Split(ids, ",") {
			if id = strings.TrimSpace(id); id != "" && !strings.EqualFold(id, "none") {
				list = append(list, id)
			}
		}
		if err := s.SetMods(list, status); err != nil {
			return err
		}
	}
	ms, err := game.EnabledMods(s.GameDir)
	if err != nil {
		return err
	}
	if len(ms) > 0 {
		var names []string
		for _, m := range ms {
			names = append(names, m.Name)
		}
		status("Sysop add-ons: " + strings.Join(names, ", "))
	}
	return nil
}
