package world

import "strings"

// Ship classes by number, not name: a game may rename its classes
// (twmp's ship editor patches the names into the programs), but 1.03d
// knows the escape pod as class 0 and the Imperial StarShip, the one a
// commission buys, as class 9, and the Shipyards' catalogue numbers its
// entries by class ("Ship Category #9").
const (
	PodClass      = 0
	StarShipClass = 9
)

// stockNames are the stock names of the classes above, for a ship type
// met before the catalogue is read.
var stockNames = map[int]string{PodClass: "Escape Pod", StarShipClass: "Imperial StarShip"}

// fullCatalogue is the entries the Shipyards list: every class but the
// pod.
const fullCatalogue = 15

// IsClass says whether a ship type, as a status or sector display shows
// it, is of class c: by the catalogue once the rival has read it, else
// by the class's stock name.
func (w *World) IsClass(shipType string, c int) bool {
	if shipType == "" {
		return false
	}
	if c == PodClass {
		return w.Pod(shipType)
	}
	if s, ok := w.ShipClass(shipType); ok {
		return s.Number == c
	}
	return strings.Contains(shipType, stockNames[c])
}

// Pod says whether a ship type is an escape pod. The Shipyards never
// sell one, so with the whole catalogue read a type it doesn't list is
// a pod, whatever the game calls it.
func (w *World) Pod(shipType string) bool {
	if shipType == "" {
		return false
	}
	if strings.Contains(shipType, stockNames[PodClass]) {
		return true
	}
	if len(w.Ships) < fullCatalogue {
		return false
	}
	_, ok := w.ShipClass(shipType)
	return !ok
}
