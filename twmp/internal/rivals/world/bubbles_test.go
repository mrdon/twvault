package world

import (
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// 30 leads into 31 and 32 (a dead-end chain): a bubble with entrance
// 30. 40 sits between 41 and 42 only: a corridor. 50 and up are the
// rest of the universe, mostly unseen.
func bubbleWorld() *World {
	w := threatWorld()
	link := func(s int, warps ...int) {
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: warps}
	}
	link(30, 31, 50, 51)
	link(31, 30, 32)
	link(32, 31)
	link(50, 30, 41, 52, 53)
	link(51, 30, 54)
	link(41, 40, 50)
	link(40, 41, 42)
	link(42, 40, 55)
	w.Here = 50
	return w
}

func TestBubbles(t *testing.T) {
	w := bubbleWorld()
	b, ok := w.BubbleOf(32)
	if !ok || b.Entrance != 30 || !slices.Equal(b.Sectors, []int{31, 32}) {
		t.Fatalf("bubble of 32: %+v %v; all %+v", b, ok, w.Bubbles())
	}
	if b.Confidence <= 0 || b.Confidence >= 10 {
		t.Errorf("confidence %d: some of the sectors around are unseen", b.Confidence)
	}
	if _, ok := w.BubbleOf(50); ok {
		t.Error("50 opens onto unseen space: not a bubble")
	}
	if !w.IsCorridor(40) {
		t.Error("40 has two entrances, both seen")
	}
	if w.IsCorridor(50) {
		t.Error("50 has four ways in")
	}
	w.Lanes = map[int]bool{32: true}
	w.Forget()
	if _, ok := w.BubbleOf(32); ok {
		t.Error("a bubble is never a lane")
	}
	w.Lanes = nil
	w.Forget()
	w.MarkBackdoor(31)
	if _, ok := w.BubbleOf(31); ok {
		t.Error("a bubble with a back door is not trusted")
	}
}

// The night's style leans the choice: a bubble or a corridor.
func TestParkStyle(t *testing.T) {
	w := bubbleWorld()
	if s, _ := w.ParkSpotStyled(4, InBubble); s != 31 && s != 32 {
		t.Errorf("bubble style parked in %d", s)
	}
	if s, _ := w.ParkSpotStyled(4, Corridor); !w.IsCorridor(s) {
		t.Errorf("corridor style parked in %d", s)
	}
}
