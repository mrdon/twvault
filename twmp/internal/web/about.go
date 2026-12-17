package web

import "net/http"

// About, and the Play, Win and Host pages the home page's columns link
// to: public, for someone deciding whether to dial in.
var aboutPages = []struct{ path, tmpl, title string }{
	{"/about", "about", "About"},
	{"/play", "about_play", "Play"},
	{"/win", "about_win", "Win"},
	{"/host", "about_host", "Host"},
}

func (s *Server) aboutRoutes(mux *http.ServeMux) {
	for _, p := range aboutPages {
		mux.HandleFunc("GET "+p.path, func(w http.ResponseWriter, r *http.Request) {
			s.render(w, r, http.StatusOK, p.tmpl, page{Title: p.title, Nav: p.tmpl})
		})
	}
}
