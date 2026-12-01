package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/maintenance"
)

func maintenanceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, maintenance.ErrNotFound):
		writeError(w, 404, err.Error())
	case errors.Is(err, maintenance.ErrForbidden):
		writeError(w, 403, err.Error())
	case errors.Is(err, maintenance.ErrCritical):
		writeError(w, 409, err.Error())
	default:
		slog.Error("Maintenance storage failed", "error", err)
		writeError(w, 503, "Maintenance is temporarily unavailable")
	}
}
func maintenanceOffset(w http.ResponseWriter, r *http.Request) (int, bool) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeError(w, 400, "Invalid query parameters")
		return 0, false
	}
	offset := 0
	for key, values := range q {
		if key != "offset" || len(values) != 1 {
			writeError(w, 400, "Use a single offset parameter")
			return 0, false
		}
		offset, err = strconv.Atoi(values[0])
	}
	if err != nil || offset < 0 || offset > 1000000 {
		writeError(w, 400, "offset must be between 0 and 1000000")
		return 0, false
	}
	return offset, true
}
func registerMaintenance(mux *http.ServeMux, a *authHandler, store *maintenance.Store) {
	registerAlertLifecycle(mux, a, store.Pool)
	readers := []auth.Role{auth.FleetManager, auth.Pilot, auth.MaintenanceTechnician}
	editors := []auth.Role{auth.FleetManager, auth.MaintenanceTechnician}
	mux.HandleFunc("GET /api/v1/drones/{id}/maintenance", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		id, ok := droneID(w, r)
		if !ok {
			return
		}
		offset, ok := maintenanceOffset(w, r)
		if !ok {
			return
		}
		result, err := store.Overview(r.Context(), currentUser(r), id, offset)
		if err != nil {
			maintenanceError(w, err)
			return
		}
		writeJSON(w, 200, result)
	}, readers...))
	mux.HandleFunc("GET /api/v1/maintenance/notifications", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		offset, ok := maintenanceOffset(w, r)
		if !ok {
			return
		}
		result, err := store.Notifications(r.Context(), currentUser(r), offset)
		if err != nil {
			maintenanceError(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"notifications": result})
	}, readers...))
	mux.HandleFunc("POST /api/v1/maintenance/notifications/{id}/read", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !audit.ValidID(id) {
			writeError(w, 400, "Notification ID must be a UUID")
			return
		}
		if err := store.ReadNotification(r.Context(), currentUser(r), id); err != nil {
			maintenanceError(w, err)
			return
		}
		w.WriteHeader(204)
	}, readers...)))
	mux.HandleFunc("PUT /api/v1/drones/{id}/maintenance/threshold", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		id, ok := droneID(w, r)
		if !ok {
			return
		}
		var input maintenance.Threshold
		if !readJSON(w, r, &input) {
			return
		}
		if input.DueSeconds != nil && *input.DueSeconds <= 0 {
			writeError(w, 400, "due_seconds must be positive or null")
			return
		}
		if _, err := store.Change(r.Context(), currentUser(r), id, input); err != nil {
			maintenanceError(w, err)
			return
		}
		w.WriteHeader(204)
	}, editors...)))
	mux.HandleFunc("POST /api/v1/drones/{id}/maintenance/issues", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		id, ok := droneID(w, r)
		if !ok {
			return
		}
		var input maintenance.Issue
		if !readJSONWithLimit(w, r, &input, 32<<10) {
			return
		}
		if err := input.Validate(); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		result, err := store.Change(r.Context(), currentUser(r), id, input)
		if err != nil {
			maintenanceError(w, err)
			return
		}
		writeJSON(w, 201, map[string]string{"id": result})
	}, readers...)))
	mux.HandleFunc("POST /api/v1/drones/{id}/maintenance/services", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		id, ok := droneID(w, r)
		if !ok {
			return
		}
		var input maintenance.Service
		if !readJSONWithLimit(w, r, &input, 32<<10) {
			return
		}
		if err := input.Validate(); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		result, err := store.Change(r.Context(), currentUser(r), id, input)
		if err != nil {
			maintenanceError(w, err)
			return
		}
		writeJSON(w, 201, map[string]string{"id": result})
	}, editors...)))
}
