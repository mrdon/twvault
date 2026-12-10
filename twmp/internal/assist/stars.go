package assist

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
)

// Stars: the built-in actions grew past what a bar or a menu can list
// flatly (player feedback), so the player stars the ones they use. A
// front end shows the starred items and the pinned ones (Item.Starred,
// Item.Pinned) and keeps the rest one step away, in groups. Stars are
// by item ID, so any item the helper offers can be starred without the
// helper knowing it; one not offered here simply doesn't show.

// Stars keeps the items a player starred, in every game (the web app
// keeps them on the account). Load returns nil when the player never
// chose, so the defaults apply.
type Stars interface {
	Load(ctx context.Context) ([]string, error)
	Save(ctx context.Context, ids []string) error
}

// defaultStars are what a player who never starred anything sees: what
// the HUD showed before stars, so nothing feels missing on first use.
// Their own scripts are starred too (starredByDefault).
var defaultStars = []string{"goto", "smartmove", "explore", "probe", "ask", "change", "question"}

const (
	maxStars     = 200
	maxStarID    = 200
	starsTimeout = 3 * time.Second
)

// unstarrable sections hold what isn't an action: they have their own
// menus, so their items carry no star.
func unstarrable(section string) bool {
	return section == SectionReports || section == SectionSettings
}

// pinned items show whatever the stars: what follows from where the
// ship is (the pair being traded, Again, Auto-haggle), and the model's
// draft while there is one, which the player must run, save or drop.
func pinned(section, id string) bool {
	return section == SectionHere || strings.HasPrefix(id, "draft:")
}

func starredByDefault(id string) bool {
	return slices.Contains(defaultStars, id) || strings.HasPrefix(id, "script:")
}

// loadStars reads the player's stars as the call starts. A failure
// leaves the defaults: play goes on.
func (h *helper) loadStars(ctx context.Context) {
	if h.opts.Stars == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, starsTimeout)
	defer cancel()
	ids, err := h.opts.Stars.Load(ctx)
	if err != nil {
		log.Error("assist: load stars", "err", err)
		return
	}
	if ids != nil {
		h.stars = map[string]bool{}
		for _, id := range ids {
			h.stars[id] = true
		}
	}
}

func (h *helper) starred(id string) bool {
	if h.stars == nil {
		return starredByDefault(id)
	}
	return h.stars[id]
}

// markStars says on each action item whether it is starred or pinned.
func (h *helper) markStars(v *View) {
	for _, s := range v.Sections {
		if unstarrable(s.ID) {
			continue
		}
		for i := range s.Items {
			it := &s.Items[i]
			it.Starred, it.Pinned = h.starred(it.ID), pinned(s.ID, it.ID)
		}
	}
}

// starInput takes a star or unstar. It isn't "anything" that closes a
// report: the report stays open while the player stars what it offers,
// and an errand runs on.
func (h *helper) starInput(in Input) {
	if err := h.star(in.Star, in.Starred); err != nil {
		h.setNote(fail(err.Error()))
	}
	h.publish()
}

// star stars or unstars an item and saves the stars. The first change
// writes the defaults down, so a player's stars then stay theirs as
// the defaults change.
func (h *helper) star(id string, on bool) error {
	switch {
	case id == "" || len(id) > maxStarID:
		return errors.New("That can't be starred.")
	case on && !h.starred(id) && len(h.stars) >= maxStars:
		return errors.New("That's plenty of stars: unstar one first.")
	}
	if h.stars == nil {
		h.stars = map[string]bool{}
		for _, d := range defaultStars {
			h.stars[d] = true
		}
		for _, sc := range h.scripts {
			h.stars["script:"+sc.ID] = true
		}
	}
	if on {
		h.stars[id] = true
	} else {
		delete(h.stars, id)
	}
	h.saveStars()
	return nil
}

// starNew stars a script just saved, as the defaults star every script
// the player has: a script written to use shows where it is used.
func (h *helper) starNew(id string) {
	if h.stars != nil && !h.stars[id] && len(h.stars) < maxStars {
		h.stars[id] = true
		h.saveStars()
	}
}

// saveStars writes the stars on the helper's goroutine: one small row,
// and in order, so a quick star then unstar can't land the wrong way
// round. A failure keeps them for this call.
func (h *helper) saveStars() {
	if h.opts.Stars == nil {
		return
	}
	ids := make([]string, 0, len(h.stars))
	for id := range h.stars {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(h.ctx), starsTimeout)
	defer cancel()
	if err := h.opts.Stars.Save(ctx, ids); err != nil {
		log.Error("assist: save stars", "err", err)
	}
}
