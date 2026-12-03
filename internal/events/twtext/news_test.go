package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The public news and rankings of real 1.03d sessions: a Daily Journal
// at login with a kill, its taunt and the Ferrengi moving; one with an
// announcement; one of two pages, an announcement cut by the page break,
// read again from the computer's history; one the game broke before
// its date; and the trader rankings listed
// by values and by titles.
func TestNewsAndRankings(t *testing.T) {
	for _, c := range []struct{ session, want string }{
		{"103d_destroyed_mail.jsonl", "103d_destroyed_news.want"},
		{"103d_rankings.jsonl", "103d_rankings.want"},
		{"103d_journal_pages.jsonl", "103d_journal_pages.want"},
		// A loss the game broke before its date (from a TW Kelvin game).
		{"103d_journal_wrap.jsonl", "103d_journal_wrap.want"},
	} {
		golden(t, c.want, decodeSession(t, c.session, events.TypeNews, events.TypeRankings))
	}
}

// The rankings' columns come from the dashed line, so a long name or a
// corporation number lands in the right field.
func TestRankingsColumns(t *testing.T) {
	var r rankings
	got := r.turn("Ranking Traders...\n" +
		"           Trade Wars 2002 Trader Rankings : 12/03/38 02:13:47 PM\n\n" +
		"         Rank  Alignment Corp        Trader Name                Ship Type \n" +
		"--- --------------------- -- ------------------------------ ------------------ \n" +
		"  1      1,204       -310  3 Admiral Ann of the Rim         # Ship Destroyed #\n" +
		"  2         20          0  ** Zed                            Merchant Cruiser\n\n" +
		"Computer command (?=Help) ? ")
	jsonEq(t, "rankings", got, `{"v":0,"t":0,"type":"","seq":0,"source":"","traders":[
		{"rank":1,"name":"Admiral Ann of the Rim","experience":1204,"alignment":-310,"corp":3,"ship":"Ship Destroyed"},
		{"rank":2,"name":"Zed","experience":20,"alignment":0,"ship":"Merchant Cruiser"}]}`)
}
