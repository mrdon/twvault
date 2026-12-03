package news

import (
	"reflect"
	"testing"
)

// As a TW Kelvin game stored them before twtext joined the broken entry
// (newest first), then once a later visit stored it whole.
func TestMend(t *testing.T) {
	broken := []Item{
		{Day: "12/03/38", Kind: "", Text: "12/03/38"},
		{Day: "12/03/38", Kind: "lost", Text: "Nova's Merchant Cruiser was destroyed by StarPort Datrillian at 02:37:29 PM on"},
		{Day: "12/03/38", Kind: "attacked", Text: "Nova was attacked by Star Port Datrillian at 02:37:29 PM on 12/03/38"},
		{Day: "12/03/38", Kind: "ferrengi", Text: "The Ferrengi moved at 02:30:02 PM, on 12/03/38"},
	}
	text := func(its []Item) []string {
		var out []string
		for _, it := range its {
			out = append(out, it.Body())
		}
		return out
	}
	want := []string{
		"Nova's Merchant Cruiser was destroyed by StarPort Datrillian at 02:37:29 PM",
		"Nova was attacked by Star Port Datrillian at 02:37:29 PM",
		"The Ferrengi moved at 02:30:02 PM",
	}
	if got := text(mend(append([]Item(nil), broken...))); !reflect.DeepEqual(got, want) {
		t.Errorf("mended %q, want %q", got, want)
	}
	again := append([]Item{{Day: "12/03/38", Kind: "lost",
		Text: "Nova's Merchant Cruiser was destroyed by StarPort Datrillian at 02:37:29 PM on 12/03/38"}}, broken...)
	if got := text(mend(again)); !reflect.DeepEqual(got, want) {
		t.Errorf("with the whole entry stored too: %q, want %q", got, want)
	}
	taunt := Item{Day: "12/02/38", Text: "Tester2 DESTROYED Tester's Merchant Cruiser at 11:14:31 PM on 12/02/38\n" +
		`"May your ship self destruct Tester2!", says Tester, as he smiles knowingly.`}
	if got := taunt.Body(); got != "Tester2 DESTROYED Tester's Merchant Cruiser at 11:14:31 PM\n"+
		`"May your ship self destruct Tester2!", says Tester, as he smiles knowingly.` {
		t.Errorf("taunt body %q", got)
	}
}
