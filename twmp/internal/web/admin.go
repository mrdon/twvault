package web

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/admin"
	"github.com/mrdon/twvault/twmp/internal/audit"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/users"
)

const usersPerPage = 50

func (s *Server) adminRoutes(mux *http.ServeMux) {
	only := auth.RequireRole(users.RoleAdmin)
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, only(fn)) }
	h("GET /admin", s.adminDashboard)
	h("GET /admin/users", s.adminUsers)
	h("GET /admin/users/{id}", s.adminUser)
	h("POST /admin/users/{id}/roles", s.adminRole)
	h("POST /admin/users/{id}/disable", s.adminDisable)
	h("POST /admin/users/{id}/enable", s.adminDisable)
	h("POST /admin/users/{id}/sessions/revoke", s.adminRevokeSessions)
	h("GET /admin/audit", s.adminAudit)
	h("GET /admin/settings", s.adminSettings)
	h("POST /admin/settings/{key}", s.adminSetSetting)
	h("GET /admin/games", s.adminGames)
	h("POST /admin/games/{id}/delete", s.adminDeleteGame)
	s.adminFeedbackRoutes(h)
	h("GET /admin/activity", s.adminActivity)
}

func (s *Server) adminDashboard(w http.ResponseWriter, r *http.Request) {
	c, err := s.admin.Stats(r.Context())
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	recent, err := audit.List(r.Context(), s.auth.Pool, "", 10)
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	openFeedback, err := s.feedbackStore().CountOpen(r.Context())
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "admin_dashboard", page{Title: "Sysop console", Nav: "admin",
		Data: map[string]any{"Counts": c, "Recent": recent, "OpenFeedback": openFeedback}})
}

func (s *Server) adminUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	pageNo, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageNo = max(pageNo, 1)
	list, err := users.Search(r.Context(), s.auth.Pool, q, usersPerPage+1, (pageNo-1)*usersPerPage)
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	more := len(list) > usersPerPage
	if more {
		list = list[:usersPerPage]
	}
	s.render(w, r, http.StatusOK, "admin_users", page{Title: "Users", Nav: "users",
		Data: map[string]any{"Q": q, "Users": list, "Page": pageNo, "Prev": pageNo - 1, "Next": pageNo + 1, "More": more}})
}

type adminUserData struct {
	U          *users.User
	Roles      []string
	AllRoles   []users.Role
	Emails     []users.Email
	Identities []users.Identity
	Sessions   []auth.Session
	Audit      []audit.Entry
}

func (s *Server) adminUser(w http.ResponseWriter, r *http.Request) {
	s.showAdminUser(w, r, http.StatusOK, "")
}

func (s *Server) showAdminUser(w http.ResponseWriter, r *http.Request, status int, problem string) {
	ctx, db, id := r.Context(), s.auth.Pool, r.PathValue("id")
	if !validID(id) {
		s.errorPage(w, r, http.StatusNotFound, "No such user.")
		return
	}
	u, err := users.Get(ctx, db, id)
	if errors.Is(err, users.ErrNotFound) {
		s.errorPage(w, r, http.StatusNotFound, "No such user.")
		return
	}
	d := adminUserData{U: u}
	if err == nil {
		d.Roles, err = users.Roles(ctx, db, id)
	}
	if err == nil {
		d.AllRoles, err = users.AllRoles(ctx, db)
	}
	if err == nil {
		d.Emails, err = users.Emails(ctx, db, id)
	}
	if err == nil {
		d.Identities, err = users.Identities(ctx, db, id)
	}
	if err == nil {
		d.Sessions, err = auth.ListSessions(ctx, db, id)
	}
	if err == nil {
		d.Audit, err = audit.List(ctx, db, id, 20)
	}
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	s.render(w, r, status, "admin_user", page{Title: u.Name(), Nav: "users", Error: problem, Data: d})
}

// actorID is the signed-in admin, recorded in the audit log.
func actorID(r *http.Request) *string {
	id := auth.From(r.Context()).User.ID
	return &id
}

func (s *Server) adminRole(w http.ResponseWriter, r *http.Request) {
	id, role := r.PathValue("id"), r.PostFormValue("role")
	if !validID(id) {
		http.NotFound(w, r)
		return
	}
	var err error
	if r.PostFormValue("action") == "grant" {
		err = s.admin.GrantRole(r.Context(), actorID(r), id, role)
	} else {
		err = s.admin.RevokeRole(r.Context(), actorID(r), id, role)
	}
	s.afterAdminAction(w, r, id, "role", err)
}

func (s *Server) adminDisable(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		http.NotFound(w, r)
		return
	}
	disable := r.URL.Path == "/admin/users/"+id+"/disable"
	err := s.admin.SetDisabled(r.Context(), actorID(r), id, disable)
	ok := "enabled"
	if disable {
		ok = "disabled"
	}
	s.afterAdminAction(w, r, id, ok, err)
}

func (s *Server) adminRevokeSessions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		http.NotFound(w, r)
		return
	}
	_, err := s.admin.RevokeSessions(r.Context(), actorID(r), id)
	s.afterAdminAction(w, r, id, "signout", err)
}

func (s *Server) afterAdminAction(w http.ResponseWriter, r *http.Request, id, ok string, err error) {
	switch {
	case errors.Is(err, admin.ErrLastAdmin), errors.Is(err, users.ErrUnknownRole), errors.Is(err, users.ErrNotFound):
		s.showAdminUser(w, r, http.StatusConflict, err.Error()+".")
	case err != nil:
		s.adminError(w, r, err)
	default:
		http.Redirect(w, r, "/admin/users/"+id+"?ok="+ok, http.StatusSeeOther)
	}
}

func (s *Server) adminAudit(w http.ResponseWriter, r *http.Request) {
	entries, err := audit.List(r.Context(), s.auth.Pool, "", 200)
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "admin_audit", page{Title: "Audit log", Nav: "audit", Data: entries})
}

func (s *Server) adminError(w http.ResponseWriter, r *http.Request, err error) {
	log.Error("twmp: admin", "path", r.URL.Path, "err", err)
	s.errorPage(w, r, http.StatusInternalServerError, "The database didn't answer. Please try again.")
}

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// validID screens path ids before they reach Postgres, where a malformed
// uuid would be a query error rather than "not found".
func validID(id string) bool { return uuidRE.MatchString(id) }
