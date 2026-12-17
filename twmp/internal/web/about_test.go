package web

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestAboutPages: each of Play, Win and Host renders for a visitor who
// isn't signed in.
func TestAboutPages(t *testing.T) {
	st := newSite(t)
	for _, p := range aboutPages {
		resp, err := http.Get(st.URL + p.path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "<h1 class=\"about-title\">"+p.title+"</h1>") {
			t.Errorf("GET %s: %d", p.path, resp.StatusCode)
		}
	}
}
