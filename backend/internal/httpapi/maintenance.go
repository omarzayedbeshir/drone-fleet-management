package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/telemetry"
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

func registerMaintenance(mux *http.ServeMux, a *authHandler, pool *pgxpool.Pool) {
	readers := []auth.Role{auth.FleetManager, auth.MaintenanceTechnician}
	mux.HandleFunc("GET /api/v1/maintenance/alerts", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		rows, err := pool.Query(r.Context(), `SELECT id,drone_id,title,description,severity,status,escalation_level,created_at,acknowledged_at,acknowledged_by,escalated_at FROM maintenance_alerts WHERE organisation_id=$1 ORDER BY created_at DESC LIMIT 200`, *u.OrganisationID)
		if err != nil {
			maintenanceError(w, err)
			return
		}
		defer rows.Close()
		out := []maintenanceAlert{}
		for rows.Next() {
			var v maintenanceAlert
			if err := rows.Scan(&v.ID, &v.DroneID, &v.Title, &v.Description, &v.Severity, &v.Status, &v.EscalationLevel, &v.CreatedAt, &v.AcknowledgedAt, &v.AcknowledgedBy, &v.EscalatedAt); err != nil {
				maintenanceError(w, err)
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			maintenanceError(w, rows.Err())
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
		if in.Title == "" || len(in.Title) > 200 || len(in.Description) > 2000 || (in.Severity != "warning" && in.Severity != "critical" && in.Severity != "emergency") {
			writeError(w, 400, "Valid title, description and severity are required")
			return
		}
		u := currentUser(r)
		tx, err := pool.Begin(r.Context())
		if err != nil {
			maintenanceError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		var v maintenanceAlert
		err = tx.QueryRow(r.Context(), `INSERT INTO maintenance_alerts(organisation_id,drone_id,title,description,severity) VALUES($1,$2,$3,$4,$5) RETURNING id,drone_id,title,description,severity,status,escalation_level,created_at,acknowledged_at,acknowledged_by,escalated_at`, *u.OrganisationID, in.DroneID, in.Title, in.Description, in.Severity).Scan(&v.ID, &v.DroneID, &v.Title, &v.Description, &v.Severity, &v.Status, &v.EscalationLevel, &v.CreatedAt, &v.AcknowledgedAt, &v.AcknowledgedBy, &v.EscalatedAt)
		if err != nil {
			maintenanceError(w, err)
			return
		}
		if err = (audit.PostgresRecorder{}).Record(r.Context(), tx, audit.Event{OrganisationID: *u.OrganisationID, ActorID: u.ID, ResourceType: "maintenance_alert", ResourceID: v.ID, Action: audit.Created, After: v}); err != nil {
			maintenanceError(w, err)
			return
		}
		if err = tx.Commit(r.Context()); err != nil {
			maintenanceError(w, err)
			return
		}
		_, _ = pool.Exec(r.Context(), `SELECT pg_notify('maintenance_alert_created',$1)`, v.ID)
		writeJSON(w, 201, map[string]any{"alert": v})
	}, auth.FleetManager, auth.MaintenanceTechnician)))

	mux.HandleFunc("POST /api/v1/maintenance/alerts/{id}/acknowledge", a.sameOrigin(a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		id := r.PathValue("id")
		tx, err := pool.Begin(r.Context())
		if err != nil {
			maintenanceError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		var before maintenanceAlert
		err = tx.QueryRow(r.Context(), `SELECT id,drone_id,title,description,severity,status,escalation_level,created_at,acknowledged_at,acknowledged_by,escalated_at FROM maintenance_alerts WHERE organisation_id=$1 AND id=$2 FOR UPDATE`, *u.OrganisationID, id).Scan(&before.ID, &before.DroneID, &before.Title, &before.Description, &before.Severity, &before.Status, &before.EscalationLevel, &before.CreatedAt, &before.AcknowledgedAt, &before.AcknowledgedBy, &before.EscalatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "Alert not found")
			return
		}
		if err != nil {
			maintenanceError(w, err)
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
				maintenanceError(w, err)
				return
			}
			if err = (audit.PostgresRecorder{}).Record(r.Context(), tx, audit.Event{OrganisationID: *u.OrganisationID, ActorID: u.ID, ResourceType: "maintenance_alert", ResourceID: id, Action: audit.Updated, Before: before, After: after}); err != nil {
				maintenanceError(w, err)
				return
			}
			before = after
		}
		if err = tx.Commit(r.Context()); err != nil {
			maintenanceError(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"alert": before})
	}, readers...)))

	mux.HandleFunc("GET /api/v1/drones/{id}/battery-retirements", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		id, ok := droneID(w, r)
		if !ok {
			return
		}
		u := currentUser(r)
		rows, err := pool.Query(r.Context(), `SELECT id,drone_id,battery_serial,cycles_at_retirement,rated_cycles,reason,retired_at,retired_by FROM battery_retirements WHERE organisation_id=$1 AND drone_id=$2 ORDER BY retired_at DESC`, *u.OrganisationID, id)
		if err != nil {
			maintenanceError(w, err)
			return
		}
		defer rows.Close()
		out := []batteryRetirement{}
		for rows.Next() {
			var v batteryRetirement
			if err := rows.Scan(&v.ID, &v.DroneID, &v.BatterySerial, &v.CyclesAtRetirement, &v.RatedCycles, &v.Reason, &v.RetiredAt, &v.RetiredBy); err != nil {
				maintenanceError(w, err)
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			maintenanceError(w, rows.Err())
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
			maintenanceError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		err = tx.QueryRow(r.Context(), `INSERT INTO battery_retirements(organisation_id,drone_id,battery_serial,cycles_at_retirement,rated_cycles,reason,retired_by)
          SELECT $1,d.id,$3,d.battery_cycles,d.battery_rated_cycles,$4,$5 FROM drones d WHERE d.organisation_id=$1 AND d.id=$2
          RETURNING id,drone_id,battery_serial,cycles_at_retirement,rated_cycles,reason,retired_at,retired_by`, *u.OrganisationID, id, in.BatterySerial, in.Reason, u.ID).Scan(&v.ID, &v.DroneID, &v.BatterySerial, &v.CyclesAtRetirement, &v.RatedCycles, &v.Reason, &v.RetiredAt, &v.RetiredBy)
		if err != nil {
			maintenanceError(w, err)
			return
		}
		if err = (audit.PostgresRecorder{}).Record(r.Context(), tx, audit.Event{OrganisationID: *u.OrganisationID, ActorID: u.ID, ResourceType: "battery_retirement", ResourceID: v.ID, Action: audit.Created, After: v}); err != nil {
			maintenanceError(w, err)
			return
		}
		if err = tx.Commit(r.Context()); err != nil {
			maintenanceError(w, err)
			return
		}
		writeJSON(w, 201, map[string]any{"retirement": v})
	}, auth.FleetManager, auth.MaintenanceTechnician)))
}

func maintenanceError(w http.ResponseWriter, err error) {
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

// RunMaintenanceEscalation advances unacknowledged critical alerts. Call once per minute.
func RunMaintenanceEscalation(ctx context.Context, pool *pgxpool.Pool) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rows, err := pool.Query(ctx, `UPDATE maintenance_alerts SET escalation_level=CASE WHEN created_at<=clock_timestamp()-interval '30 minutes' THEN 2 ELSE 1 END,escalated_at=clock_timestamp()
          WHERE status='open' AND severity IN ('critical','emergency')
            AND created_at<=clock_timestamp()-interval '15 minutes'
            AND escalation_level < CASE WHEN created_at<=clock_timestamp()-interval '30 minutes' THEN 2 ELSE 1 END
          RETURNING id,escalation_level`)
			if err != nil {
				slog.Error("Alert escalation failed", "error", err)
				continue
			}
			for rows.Next() {
				var id string
				var level int
				if rows.Scan(&id, &level) == nil {
					_, _ = pool.Exec(ctx, `SELECT pg_notify('maintenance_alert_escalated',$1)`, id+":"+strconv.Itoa(level))
				}
			}
			rows.Close()
		}
	}
}
