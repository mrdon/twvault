package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

// TestDirectoryIndex covers the history pages' URLs: a directory serves
// its index.html, and the bare name redirects to the directory.
func TestDirectoryIndex(t *testing.T) {
	src := fstest.MapFS{
		"index.html":          {Data: []byte("<p>play</p>")},
		"versions/index.html": {Data: []byte("<p>versions</p>")},
		"versions/2ba.html":   {Data: []byte("<p>2ba</p>")},
	}
	s, err := loadSite(src, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		code int
		body string
	}{
		{"/versions/", 200, "<p>versions</p>"},
		{"/versions/2ba.html", 200, "<p>2ba</p>"},
		{"/versions", http.StatusMovedPermanently, ""},
		{"/versions/index.html", 200, "<p>versions</p>"},
		{"/nope/", 404, ""},
		{"/", 200, "<p>play</p>"},
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.code {
			t.Errorf("%s: status %d, want %d", tc.path, w.Code, tc.code)
		}
		if tc.body != "" && w.Body.String() != tc.body {
			t.Errorf("%s: body %q, want %q", tc.path, w.Body.String(), tc.body)
		}
		if tc.code == http.StatusMovedPermanently && w.Header().Get("Location") != tc.path+"/" {
			t.Errorf("%s: redirect to %q", tc.path, w.Header().Get("Location"))
		}
	}
}
