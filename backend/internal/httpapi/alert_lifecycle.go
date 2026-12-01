// Adapted from Ali Sprint 3 (bced3dc), integrated with transactional inbox delivery.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
)

type maintenanceAlert struct {
	ID              string     `json:"id"`
	DroneID         string     `json:"drone_id"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	Severity        string     `json:"severity"`
	Status          string     `json:"status"`
	EscalationLevel int        `json:"escalation_level"`
	CreatedAt       time.Time  `json:"created_at"`
	AcknowledgedAt  *time.Time `json:"acknowledged_at"`
	AcknowledgedBy  *string    `json:"acknowledged_by"`
	EscalatedAt     *time.Time `json:"escalated_at"`
}

type batteryRetirement struct {
	ID                 string    `json:"id"`
	DroneID            string    `json:"drone_id"`
	BatterySerial      string    `json:"battery_serial"`
	CyclesAtRetirement int64     `json:"cycles_at_retirement"`
	RatedCycles        *int64    `json:"rated_cycles"`
	Reason             string    `json:"reason"`
	RetiredAt          time.Time `json:"retired_at"`
	RetiredBy          string    `json:"retired_by"`
}

func registerAlertLifecycle(mux *http.ServeMux, a *authHandler, pool *pgxpool.Pool) {
	readers := []auth.Role{auth.FleetManager, auth.MaintenanceTechnician}
	mux.HandleFunc("GET /api/v1/maintenance/alerts", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		rows, err := pool.Query(r.Context(), `SELECT id,drone_id,title,description,severity,status,escalation_level,created_at,acknowledged_at,acknowledged_by,escalated_at FROM maintenance_alerts WHERE organisation_id=$1 ORDER BY created_at DESC LIMIT 200`, *u.OrganisationID)
		if err != nil {
			alertLifecycleError(w, err)
			return
		}
		defer rows.Close()
		out := []maintenanceAlert{}
		for rows.Next() {
			var v maintenanceAlert
			if err := rows.Scan(&v.ID, &v.DroneID, &v.Title, &v.Description, &v.Severity, &v.Status, &v.EscalationLevel, &v.CreatedAt, &v.AcknowledgedAt, &v.AcknowledgedBy, &v.EscalatedAt); err != nil {
				alertLifecycleError(w, err)
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			alertLifecycleError(w, rows.Err())
			return
		}
		writeJSON(w, 200, map[string]any{"alerts": out})
	}, readers...))

	// Alert producers use this endpoint to create alerts; notification-read state remains separate.
	mux.HandleFunc("POST /api/v1/maintenance/alerts", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			DroneID     string `json:"drone_id"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Severity    string `json:"severity"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		in.Title = strings.TrimSpace(in.Title)
		in.Description = strings.TrimSpace(in.Description)
		if !audit.ValidID(in.DroneID) || in.Title == "" || len(in.Title) > 200 || len(in.Description) > 2000 || (in.Severity != "warning" && in.Severity != "critical" && in.Severity != "emergency") {
			writeError(w, 400, "Valid title, description and severity are required")
			return
		}
		u := currentUser(r)
		tx, err := pool.Begin(r.Context())
		if err != nil {
			alertLifecycleError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		if _, err = tx.Exec(r.Context(), `SELECT set_config('aerosync.actor_id',$1,true)`, u.ID); err != nil {
			alertLifecycleError(w, err)
			return
		}
		var v maintenanceAlert
		var found string
		if err = tx.QueryRow(r.Context(), `SELECT id::text FROM drones WHERE organisation_id=$1 AND id=$2 FOR UPDATE`, *u.OrganisationID, in.DroneID).Scan(&found); err != nil {
			alertLifecycleError(w, err)
			return
		}
		err = tx.QueryRow(r.Context(), `INSERT INTO maintenance_alerts(organisation_id,drone_id,title,description,severity) VALUES($1,$2,$3,$4,$5) RETURNING id,drone_id,title,description,severity,status,escalation_level,created_at,acknowledged_at,acknowledged_by,escalated_at`, *u.OrganisationID, in.DroneID, in.Title, in.Description, in.Severity).Scan(&v.ID, &v.DroneID, &v.Title, &v.Description, &v.Severity, &v.Status, &v.EscalationLevel, &v.CreatedAt, &v.AcknowledgedAt, &v.AcknowledgedBy, &v.EscalatedAt)
		if err != nil {
			alertLifecycleError(w, err)
			return
		}
		if err = tx.Commit(r.Context()); err != nil {
			alertLifecycleError(w, err)
			return
		}
		writeJSON(w, 201, map[string]any{"alert": v})
	}, auth.FleetManager, auth.MaintenanceTechnician)))

	mux.HandleFunc("POST /api/v1/maintenance/alerts/{id}/acknowledge", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		id := r.PathValue("id")
		if !audit.ValidID(id) {
			writeError(w, 400, "Alert ID must be a UUID")
			return
		}
		tx, err := pool.Begin(r.Context())
		if err != nil {
			alertLifecycleError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		if _, err = tx.Exec(r.Context(), `SELECT set_config('aerosync.actor_id',$1,true)`, u.ID); err != nil {
			alertLifecycleError(w, err)
			return
		}
		var before maintenanceAlert
		err = tx.QueryRow(r.Context(), `SELECT id,drone_id,title,description,severity,status,escalation_level,created_at,acknowledged_at,acknowledged_by,escalated_at FROM maintenance_alerts WHERE organisation_id=$1 AND id=$2 FOR UPDATE`, *u.OrganisationID, id).Scan(&before.ID, &before.DroneID, &before.Title, &before.Description, &before.Severity, &before.Status, &before.EscalationLevel, &before.CreatedAt, &before.AcknowledgedAt, &before.AcknowledgedBy, &before.EscalatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "Alert not found")
			return
		}
		if err != nil {
			alertLifecycleError(w, err)
			return
		}
		if before.Status == "resolved" {
			writeError(w, 409, "Resolved alerts cannot be acknowledged")
			return
		}
		if before.Status == "open" {
			var after maintenanceAlert
			err = tx.QueryRow(r.Context(), `UPDATE maintenance_alerts SET status='acknowledged',acknowledged_at=clock_timestamp(),acknowledged_by=$3 WHERE organisation_id=$1 AND id=$2 RETURNING id,drone_id,title,description,severity,status,escalation_level,created_at,acknowledged_at,acknowledged_by,escalated_at`, *u.OrganisationID, id, u.ID).Scan(&after.ID, &after.DroneID, &after.Title, &after.Description, &after.Severity, &after.Status, &after.EscalationLevel, &after.CreatedAt, &after.AcknowledgedAt, &after.AcknowledgedBy, &after.EscalatedAt)
			if err != nil {
				alertLifecycleError(w, err)
				return
			}
			before = after
		}
		if err = tx.Commit(r.Context()); err != nil {
			alertLifecycleError(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"alert": before})
	}, readers...)))

	mux.HandleFunc("POST /api/v1/maintenance/alerts/{id}/resolve", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !audit.ValidID(id) {
			writeError(w, 400, "Alert ID must be a UUID")
			return
		}
		u := currentUser(r)
		tx, err := pool.Begin(r.Context())
		if err != nil {
			alertLifecycleError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		var code string
		var resolved *time.Time
		if err = tx.QueryRow(r.Context(), `SELECT code,resolved_at FROM maintenance_alerts WHERE organisation_id=$1 AND id=$2 FOR UPDATE`, *u.OrganisationID, id).Scan(&code, &resolved); err != nil {
			alertLifecycleError(w, err)
			return
		}
		if !strings.HasPrefix(code, "manual:") {
			writeError(w, 409, "Clear the telemetry condition or resolve the pilot report through a service record")
			return
		}
		if resolved == nil {
			if _, err = tx.Exec(r.Context(), `SELECT set_config('aerosync.actor_id',$1,true)`, u.ID); err != nil {
				alertLifecycleError(w, err)
				return
			}
			if _, err = tx.Exec(r.Context(), `UPDATE maintenance_alerts SET status='resolved' WHERE organisation_id=$1 AND id=$2`, *u.OrganisationID, id); err != nil {
				alertLifecycleError(w, err)
				return
			}
		}
		if err = tx.Commit(r.Context()); err != nil {
			alertLifecycleError(w, err)
			return
		}
		w.WriteHeader(204)
	}, readers...)))

	mux.HandleFunc("GET /api/v1/drones/{id}/battery-retirements", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		id, ok := droneID(w, r)
		if !ok {
			return
		}
		u := currentUser(r)
		offset, ok := maintenanceOffset(w, r)
		if !ok {
			return
		}
		var found string
		if err := pool.QueryRow(r.Context(), `SELECT id::text FROM drones WHERE organisation_id=$1 AND id=$2`, *u.OrganisationID, id).Scan(&found); err != nil {
			alertLifecycleError(w, err)
			return
		}
		rows, err := pool.Query(r.Context(), `SELECT id,drone_id,battery_serial,cycles_at_retirement,rated_cycles,reason,retired_at,retired_by FROM battery_retirements WHERE organisation_id=$1 AND drone_id=$2 ORDER BY retired_at DESC,id LIMIT 100 OFFSET $3`, *u.OrganisationID, id, offset)
		if err != nil {
			alertLifecycleError(w, err)
			return
		}
		defer rows.Close()
		out := []batteryRetirement{}
		for rows.Next() {
			var v batteryRetirement
			if err := rows.Scan(&v.ID, &v.DroneID, &v.BatterySerial, &v.CyclesAtRetirement, &v.RatedCycles, &v.Reason, &v.RetiredAt, &v.RetiredBy); err != nil {
				alertLifecycleError(w, err)
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			alertLifecycleError(w, rows.Err())
			return
		}
		writeJSON(w, 200, map[string]any{"retirements": out})
	}, readers...))
	mux.HandleFunc("POST /api/v1/drones/{id}/battery-retirements", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		id, ok := droneID(w, r)
		if !ok {
			return
		}
		u := currentUser(r)
		var in struct {
			BatterySerial string `json:"battery_serial"`
			Reason        string `json:"reason"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		in.BatterySerial = strings.TrimSpace(in.BatterySerial)
		in.Reason = strings.TrimSpace(in.Reason)
		if in.BatterySerial == "" || len(in.BatterySerial) > 200 || len(in.Reason) < 5 || len(in.Reason) > 1000 {
			writeError(w, 400, "Battery serial and a 5–1000 character retirement reason are required")
			return
		}
		var v batteryRetirement
		tx, err := pool.Begin(r.Context())
		if err != nil {
			alertLifecycleError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		if _, err = tx.Exec(r.Context(), `SELECT set_config('aerosync.actor_id',$1,true)`, u.ID); err != nil {
			alertLifecycleError(w, err)
			return
		}
		err = tx.QueryRow(r.Context(), `INSERT INTO battery_retirements(organisation_id,drone_id,battery_serial,cycles_at_retirement,rated_cycles,reason,retired_by)
          SELECT $1,d.id,$3,d.battery_cycles,d.battery_rated_cycles,$4,$5 FROM drones d WHERE d.organisation_id=$1 AND d.id=$2
          RETURNING id,drone_id,battery_serial,cycles_at_retirement,rated_cycles,reason,retired_at,retired_by`, *u.OrganisationID, id, in.BatterySerial, in.Reason, u.ID).Scan(&v.ID, &v.DroneID, &v.BatterySerial, &v.CyclesAtRetirement, &v.RatedCycles, &v.Reason, &v.RetiredAt, &v.RetiredBy)
		if err != nil {
			alertLifecycleError(w, err)
			return
		}
		if err = (audit.PostgresRecorder{}).Record(r.Context(), tx, audit.Event{OrganisationID: *u.OrganisationID, ActorID: u.ID, ResourceType: "battery_retirement", ResourceID: v.ID, Action: audit.Created, After: v}); err != nil {
			alertLifecycleError(w, err)
			return
		}
		if err = tx.Commit(r.Context()); err != nil {
			alertLifecycleError(w, err)
			return
		}
		writeJSON(w, 201, map[string]any{"retirement": v})
	}, auth.FleetManager, auth.MaintenanceTechnician)))
}

func alertLifecycleError(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "Drone or alert not found")
		return
	}
	if strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
		writeError(w, 409, "This battery serial number has already been retired")
		return
	}
	slog.Error("Maintenance operation failed", "error", err)
	writeError(w, 503, "Maintenance service is temporarily unavailable")
}

// Escalation and durable inbox delivery share a single database transaction.
// Exposed as one step so boundary, retry and rollback behavior can be tested.
func escalateMaintenance(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `UPDATE maintenance_alerts SET escalation_level=CASE WHEN created_at<=statement_timestamp()-interval '30 minutes' THEN 2 ELSE 1 END,escalated_at=clock_timestamp()
 WHERE status='open' AND severity IN ('critical','emergency')
 AND created_at<=statement_timestamp()-interval '15 minutes'
 AND escalation_level<CASE WHEN created_at<=statement_timestamp()-interval '30 minutes' THEN 2 ELSE 1 END`)
	return err
}
func RunMaintenanceEscalation(ctx context.Context, pool *pgxpool.Pool) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := escalateMaintenance(ctx, pool); err != nil && ctx.Err() == nil {
			slog.Error("Alert escalation failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
