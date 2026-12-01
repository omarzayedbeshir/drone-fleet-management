package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/aipolicy"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
)

func registerAISettings(mux *http.ServeMux, a *authHandler, store *aipolicy.Store) {
	mux.HandleFunc("GET /api/v1/ai-settings", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		enabled, err := store.Enabled(r.Context(), *currentUser(r).OrganisationID)
		if err != nil {
			slog.Error("Read AI settings failed", "error", err)
			writeError(w, 503, "AI settings unavailable")
			return
		}
		writeJSON(w, 200, map[string]bool{"enabled": enabled})
	}, auth.FleetManager))
	mux.HandleFunc("PUT /api/v1/ai-settings", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Enabled *bool `json:"enabled"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if input.Enabled == nil {
			writeError(w, 400, "enabled is required")
			return
		}
		user := currentUser(r)
		if err := store.SetEnabled(r.Context(), *user.OrganisationID, user.ID, *input.Enabled); err != nil {
			slog.Error("Update AI settings failed", "error", err)
			writeError(w, 503, "AI settings unavailable")
			return
		}
		w.WriteHeader(204)
	}, auth.FleetManager)))
}
