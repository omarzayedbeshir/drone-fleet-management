package reports

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
)

var ErrKind = errors.New("Unknown report type")
var ErrUnavailable = errors.New("Maintenance service history is not available in this build")
var ErrTooLarge = errors.New("Report exceeds 5000 records; contact your administrator")
var ErrForbidden = errors.New("Report access is forbidden")

// MaintenanceReader is the integration point for the maintenance team's actual service records.
// It must filter by the authenticated organisation and honor the requested row limit.
type MaintenanceReader interface {
	Report(context.Context, string, int) (Table, error)
}
type Store struct {
	Pool        *pgxpool.Pool
	Freshness   time.Duration
	Maintenance MaintenanceReader
}

const maxRows = 5000

func (s Store) Read(ctx context.Context, user auth.User, kind string) (Table, error) {
	if user.Role != auth.FleetManager || user.OrganisationID == nil {
		return Table{}, ErrForbidden
	}
	org := *user.OrganisationID
	if kind == "maintenance" {
		if s.Maintenance == nil {
			return Table{}, ErrUnavailable
		}
		t, err := s.Maintenance.Report(ctx, org, maxRows+1)
		if len(t.Rows) > maxRows {
			return Table{}, ErrTooLarge
		}
		return t, err
	}
	var t Table
	var query string
	args := []any{org, maxRows + 1}
	switch kind {
	case "fleet", "maintenance-condition":
		t = Table{Title: "Fleet report", Headers: []string{"Drone ID", "Name", "Vendor", "Model", "Serial number", "Status", "Flight seconds", "Battery cycles", "Fault flags", "Last telemetry UTC"}}
		if kind == "maintenance-condition" {
			t.Title = "Maintenance condition (not service history)"
		}
		f := s.Freshness
		if f <= 0 {
			f = 30 * time.Second
		}
		args = append(args, time.Now().Add(-f))
		query = `SELECT id::text,name,vendor,model,serial_number,CASE WHEN status<>'grounded' AND (last_telemetry_at IS NULL OR last_telemetry_at<$3) THEN 'unknown' ELSE status END,flight_time_seconds::text,battery_cycles::text,COALESCE(array_to_string(fault_flags,', '),''),COALESCE(to_char(last_telemetry_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),'') FROM drones WHERE organisation_id=$1 ORDER BY id LIMIT $2`
	case "missions":
		t = Table{Title: "Mission report", Headers: []string{"Mission ID", "Drone ID", "Pilot ID", "Location", "Start UTC", "End UTC", "Near populated area", "Safety rationale", "Safety acknowledged", "Cancelled UTC"}}
		query = `SELECT id::text,drone_id::text,pilot_id::text,location,to_char(starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),to_char(ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),near_populated_area::text,COALESCE(safety_rationale,''),safety_acknowledged::text,COALESCE(to_char(cancelled_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),'') FROM missions WHERE organisation_id=$1 ORDER BY starts_at,id LIMIT $2`
	default:
		return Table{}, ErrKind
	}
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return Table{}, err
	}
	defer rows.Close()
	for rows.Next() {
		v := make([]string, len(t.Headers))
		dest := make([]any, len(v))
		for i := range v {
			dest[i] = &v[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return Table{}, err
		}
		t.Rows = append(t.Rows, v)
	}
	if err = rows.Err(); err != nil {
		return Table{}, err
	}
	if len(t.Rows) > maxRows {
		return Table{}, ErrTooLarge
	}
	return t, nil
}
