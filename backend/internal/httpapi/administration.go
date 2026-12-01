package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/administration"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
)

func administrationError(w http.ResponseWriter, err error) {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, administration.ErrInvalid), errors.Is(err, administration.ErrInvitation):
		writeError(w, 400, err.Error())
	case errors.Is(err, administration.ErrForbidden):
		writeError(w, 403, err.Error())
	case errors.Is(err, administration.ErrNotFound):
		writeError(w, 404, err.Error())
	case errors.Is(err, administration.ErrConflict):
		writeError(w, 409, err.Error())
	case errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "23503" || pg.Code == "23514"):
		writeError(w, 409, administration.ErrConflict.Error())
	default:
		slog.Error("Administration operation failed", "error", err)
		writeError(w, 503, "Administration is temporarily unavailable")
	}
}
func registerAdministration(mux *http.ServeMux, a *authHandler, s *administration.Store) {
	mux.HandleFunc("GET /api/v1/organisations", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Organisations(r.Context(), currentUser(r))
		if e != nil {
			administrationError(w, e)
			return
		}
		writeJSON(w, 200, v)
	}, auth.SystemAdministrator))
	mux.HandleFunc("POST /api/v1/organisations", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		var n administration.NewOrganisation
		if !readJSON(w, r, &n) {
			return
		}
		v, e := s.CreateOrganisation(r.Context(), currentUser(r), n)
		if e != nil {
			administrationError(w, e)
			return
		}
		v.Invitation.EmailSent = s.Mailer.Send(r.Context(), v.Invitation) == nil
		writeJSON(w, 201, v)
	}, auth.SystemAdministrator)))
	mux.HandleFunc("DELETE /api/v1/organisations/{id}", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		if e := s.DeleteOrganisation(r.Context(), currentUser(r), r.PathValue("id")); e != nil {
			administrationError(w, e)
			return
		}
		w.WriteHeader(204)
	}, auth.SystemAdministrator)))
	mux.HandleFunc("GET /api/v1/users", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Accounts(r.Context(), currentUser(r))
		if e != nil {
			administrationError(w, e)
			return
		}
		writeJSON(w, 200, v)
	}, auth.FleetManager))
	mux.HandleFunc("POST /api/v1/users", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		var n administration.NewAccount
		if !readJSON(w, r, &n) {
			return
		}
		v, e := s.CreateAccount(r.Context(), currentUser(r), n)
		if e != nil {
			administrationError(w, e)
			return
		}
		v.EmailSent = s.Mailer.Send(r.Context(), v) == nil
		writeJSON(w, 201, v)
	}, auth.FleetManager)))
	mux.HandleFunc("PATCH /api/v1/users/{id}", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		var n administration.Change
		if !readJSON(w, r, &n) {
			return
		}
		v, e := s.UpdateAccount(r.Context(), currentUser(r), r.PathValue("id"), n)
		if e != nil {
			administrationError(w, e)
			return
		}
		writeJSON(w, 200, v)
	}, auth.FleetManager)))
	mux.HandleFunc("POST /api/v1/auth/invitation", a.sameOrigin(func(w http.ResponseWriter, r *http.Request) {
		if !a.limiter.allow(r.RemoteAddr) {
			writeError(w, 429, "Too many attempts")
			return
		}
		select {
		case a.passwordSlots <- struct{}{}:
			defer func() { <-a.passwordSlots }()
		default:
			writeError(w, 503, "Authentication is busy")
			return
		}
		var n struct {
			Token    string `json:"token"`
			Password string `json:"password"`
		}
		if !readJSON(w, r, &n) {
			return
		}
		if e := s.Redeem(r.Context(), n.Token, n.Password); e != nil {
			administrationError(w, e)
			return
		}
		w.WriteHeader(204)
	}))
}
