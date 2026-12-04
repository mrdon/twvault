package tw103d

import "testing"

// The rankings by values, then by titles.
func TestReplayRankings(t *testing.T) {
	if d := replay(t, "103d_rankings_action.jsonl", 5, "rankings", `{}`); !d.OK {
		t.Errorf("values: %+v", d)
	}
	if d := replay(t, "103d_rankings_action.jsonl", 9, "rankings", `{"by":"titles"}`); !d.OK {
		t.Errorf("titles: %+v", d)
	}
}

// Scans: density with only a density scanner (no menu), holo and
// density with a holo scanner; and a probe sent to the StarDock.
func TestReplayScan(t *testing.T) {
	if d := replay(t, "103d_scan_density.jsonl", 5, "scan", `{}`); !d.OK {
		t.Errorf("density: %+v", d)
	}
	if d := replay(t, "103d_scan_probe.jsonl", 18, "scan", `{"kind":"holo"}`); !d.OK {
		t.Errorf("holo: %+v", d)
	}
	if d := replay(t, "103d_scan_probe.jsonl", 20, "scan", `{"kind":"density"}`); !d.OK {
		t.Errorf("density with holo: %+v", d)
	}
	if d := replay(t, "103d_scan_probe.jsonl", 5, "probe", `{"sector":569}`); !d.OK || *d.Sector != 569 {
		t.Errorf("probe: %+v", d)
	}
}
