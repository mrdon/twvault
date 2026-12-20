package web

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestTeePage runs captured sessions' event streams (the rivals'
// testdata) through teePage: the helper gets every byte, the page only
// the events it lists, and a trade only once it ends.
func TestTeePage(t *testing.T) {
	files, _ := filepath.Glob("../rivals/world/testdata/*.jsonl")
	if len(files) == 0 {
		t.Fatal("no captured sessions")
	}
	var all []byte
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, b...)
	}
	var mu sync.Mutex
	var sent []string
	out, err := io.ReadAll(teePage(bytes.NewReader(all), func(b []byte) {
		mu.Lock()
		sent = append(sent, string(b))
		mu.Unlock()
	}))
	if err != nil || !bytes.Equal(out, all) {
		t.Fatalf("the helper's stream changed (err %v)", err)
	}
	mu.Lock()
	defer mu.Unlock()
	seen := map[string]bool{}
	for _, s := range sent {
		if !strings.HasPrefix(s, msgEvent) {
			t.Fatalf("frame without %q: %s", msgEvent, s)
		}
		var e struct{ Type, Step string }
		if err := json.Unmarshal([]byte(s[len(msgEvent):]), &e); err != nil {
			t.Fatal(err)
		}
		if !pageEvents[e.Type] {
			t.Errorf("sent a %s", e.Type)
		}
		if e.Type == "trade" && e.Step != "done" && e.Step != "failed" {
			t.Errorf("sent a trade's %s step", e.Step)
		}
		seen[e.Type] = true
	}
	for _, want := range []string{"msg", "notice", "news", "sector", "trade", "combat", "buy", "deploy"} {
		if !seen[want] {
			t.Errorf("no %s sent", want)
		}
	}
}
