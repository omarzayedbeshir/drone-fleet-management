package missions

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
)

type AlternativeRequest struct {
	DroneID   string
	PilotID   string
	MissionID string
	StartsAt  time.Time
	EndsAt    time.Time
}
type Alternatives struct {
	Drones         []AssignmentOption `json:"drones"`
	PilotAvailable bool               `json:"pilot_available"`
}
type AlternativeStore interface {
	Alternatives(context.Context, auth.User, AlternativeRequest) (Alternatives, error)
}

func (r *AlternativeRequest) Validate() error {
	if !ValidID(r.DroneID) || !ValidID(r.PilotID) || (r.MissionID != "" && !ValidID(r.MissionID)) {
		return errors.New("Provide valid drone, pilot and optional mission UUIDs")
	}
	r.StartsAt = r.StartsAt.UTC().Truncate(time.Microsecond)
	r.EndsAt = r.EndsAt.UTC().Truncate(time.Microsecond)
	if r.StartsAt.IsZero() || r.EndsAt.IsZero() || !r.StartsAt.Before(r.EndsAt) {
		return errors.New("Provide a positive starts_at/ends_at time window")
	}
	return nil
}
func (s *PostgresStore) Alternatives(ctx context.Context, user auth.User, r AlternativeRequest) (Alternatives, error) {
	result := Alternatives{Drones: []AssignmentOption{}}
	if user.OrganisationID == nil || (user.Role != auth.FleetManager && user.Role != auth.Pilot) {
		return result, ErrForbidden
	}
	if user.Role == auth.Pilot && r.PilotID != user.ID {
		return result, ErrForbidden
	}
	org := *user.OrganisationID
	var vendor, model string
	err := s.Pool.QueryRow(ctx, `SELECT vendor,model FROM drones WHERE organisation_id=$1 AND id=$2`, org, r.DroneID).Scan(&vendor, &model)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, ErrNotFound
	}
	if err != nil {
		return result, err
	}
	if r.MissionID != "" {
		var cancelled *time.Time
		err = s.Pool.QueryRow(ctx, `SELECT cancelled_at FROM missions WHERE organisation_id=$1 AND id=$2 AND ($3::uuid IS NULL OR pilot_id=$3)`, org, r.MissionID, pilotScope(user)).Scan(&cancelled)
		if errors.Is(err, pgx.ErrNoRows) {
			return result, ErrNotFound
		}
		if err != nil {
			return result, err
		}
		if cancelled != nil {
			return result, ErrCancelled
		}
	}
	err = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE organisation_id=$1 AND id=$2 AND role='pilot' AND is_active)
 AND NOT EXISTS(SELECT 1 FROM missions WHERE organisation_id=$1 AND pilot_id=$2 AND cancelled_at IS NULL
 AND ($5::uuid IS NULL OR id<>$5) AND tstzrange(starts_at,ends_at,'[)') && tstzrange($3::timestamptz,$4::timestamptz,'[)'))`, org, r.PilotID, r.StartsAt, r.EndsAt, optionalID(r.MissionID)).Scan(&result.PilotAvailable)
	if err != nil || !result.PilotAvailable {
		return result, err
	}
	freshness := s.Freshness
	if freshness <= 0 {
		freshness = 30 * time.Second
	}
	result.Drones, err = options(ctx, s.Pool, `SELECT d.id::text,d.name || ' (' || d.serial_number || ')',true
 FROM drones d WHERE d.organisation_id=$1 AND d.id<>$2 AND d.vendor=$3 AND d.model=$4
 AND d.status='available' AND d.last_telemetry_at >= $5
 AND NOT EXISTS(SELECT 1 FROM maintenance_alerts a WHERE a.organisation_id=d.organisation_id AND a.drone_id=d.id AND a.resolved_at IS NULL)
 AND NOT EXISTS(SELECT 1 FROM missions m WHERE m.organisation_id=d.organisation_id AND m.drone_id=d.id AND m.cancelled_at IS NULL
 AND ($8::uuid IS NULL OR m.id<>$8) AND tstzrange(m.starts_at,m.ends_at,'[)') && tstzrange($6::timestamptz,$7::timestamptz,'[)'))
 ORDER BY d.name,d.serial_number,d.id LIMIT 20`, org, r.DroneID, vendor, model, time.Now().Add(-freshness), r.StartsAt, r.EndsAt, optionalID(r.MissionID))
	return result, err
}
func optionalID(id string) any {
	if id == "" {
		return nil
	}
	return id
}
