// Package aipolicy stores the organisation-wide external AI preference.
package aipolicy

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
)

type Store struct{ Pool *pgxpool.Pool }

func (s Store) Enabled(ctx context.Context, org string) (bool, error) {
	var enabled bool
	err := s.Pool.QueryRow(ctx, `SELECT ai_enabled FROM organisations WHERE id=$1`, org).Scan(&enabled)
	return enabled, err
}

func (s Store) SetEnabled(ctx context.Context, org, actor string, enabled bool) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var before bool
	if err := tx.QueryRow(ctx, `SELECT ai_enabled FROM organisations WHERE id=$1 FOR UPDATE`, org).Scan(&before); err != nil {
		return err
	}
	if before == enabled {
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE organisations SET ai_enabled=$2 WHERE id=$1`, org, enabled); err != nil {
		return err
	}
	if err := (audit.PostgresRecorder{}).Record(ctx, tx, audit.Event{OrganisationID: org, ActorID: actor, ResourceType: "organisation", ResourceID: org, Action: audit.Updated, Before: map[string]bool{"ai_enabled": before}, After: map[string]bool{"ai_enabled": enabled}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
