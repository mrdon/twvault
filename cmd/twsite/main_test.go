package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/archives/guides"
)

// TestGenerate runs the generator over the real history/ folder, so a
// malformed or uncited history file, or a template that no longer fits
// the data, fails here rather than in the web build.
func TestGenerate(t *testing.T) {
	out := t.TempDir()
	if err := generate("../../history", out); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"versions/index.html", "versions/2ba.html", "versions/1.03d.html",
		"helpers/index.html", "helpers/twhelp.html", "helpers/twhelp88.html", "helpers/twist.html",
		"guide/v/1.03d.json", "guide/h/twhelp88.json",
	} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Error(err)
		}
	}
	var hg helperGuide
	b, err := os.ReadFile(filepath.Join(out, "guide/h/twhelp88.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &hg); err != nil {
		t.Fatal(err)
	}
	if len(hg.Groups) == 0 || len(hg.Groups[0].Cmds) == 0 {
		t.Errorf("twhelp88 guide has no commands: %+v", hg.Groups)
	}
	var gh gameHistory
	b, err = os.ReadFile(filepath.Join(out, "guide/g/tradewars-2002.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &gh); err != nil {
		t.Fatal(err)
	}
	if len(gh.Versions) < 2 {
		t.Errorf("tradewars-2002 history lists %d versions", len(gh.Versions))
	}
	page, _ := os.ReadFile(filepath.Join(out, "versions/2ba.html"))
	if !strings.Contains(string(page), `href="/archives/tw2002/2002V2BA.ZIP"`) {
		t.Error("2ba page does not link its archive")
	}
}

// TestPlayerGuides checks the guides list names every guide, and each
// reader page shows its files as text beside their original bytes.
func TestPlayerGuides(t *testing.T) {
	out := t.TempDir()
	if err := generate("../../history", out); err != nil {
		t.Fatal(err)
	}
	idx, err := os.ReadFile(filepath.Join(out, "guides/index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range guides.All {
		if !strings.Contains(string(idx), `href="/guides/`+g.ID+`.html"`) {
			t.Errorf("guides list lacks %s", g.ID)
		}
		page, err := os.ReadFile(filepath.Join(out, "guides", g.ID+".html"))
		if err != nil {
			t.Error(err)
			continue
		}
		for _, f := range g.Files {
			raw, err := os.ReadFile(filepath.Join(out, "guides", g.ID, f.Base()))
			if err != nil {
				t.Error(err)
				continue
			}
			if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != f.SHA256 {
				t.Errorf("%s/%s: original bytes changed", g.ID, f.Base())
			}
		}
		if !strings.Contains(string(page), g.Sources[0]) {
			t.Errorf("%s page does not cite %s", g.ID, g.Sources[0])
		}
	}
	page, _ := os.ReadFile(filepath.Join(out, "guides/iago.html"))
	if !strings.Contains(string(page), `<pre class="dos"><span id="s-README-1"></span>`) || !strings.Contains(string(page), "╓──╥──┐") {
		t.Error("iago page does not show the CP437 text")
	}
	// Every section's link lands on its anchor.
	ix, err := guides.Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ix.Sections() {
		page, _ := os.ReadFile(filepath.Join(out, "guides", s.Guide+".html"))
		if !strings.Contains(string(page), `<span id="`+s.Anchor()+`"></span>`) {
			t.Errorf("%s page lacks anchor %s", s.Guide, s.Anchor())
			break
		}
	}
}

// TestGenerateReplaces checks a rerun removes pages it no longer makes.
func TestGenerateReplaces(t *testing.T) {
	out := t.TempDir()
	stale := filepath.Join(out, "versions", "gone.html")
	os.MkdirAll(filepath.Dir(stale), 0o755)
	os.WriteFile(stale, nil, 0o644)
	if err := generate("../../history", out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale page kept: %v", err)
	}
}
