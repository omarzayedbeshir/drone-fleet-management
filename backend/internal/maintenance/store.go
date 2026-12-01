// Package maintenance owns condition alerts, pilot reports and service history.
package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
)

var ErrNotFound = errors.New("Drone or maintenance record not found")
var ErrCritical = errors.New("Resolve critical issues and clear telemetry faults before releasing grounding")
var ErrForbidden = errors.New("This role cannot perform this maintenance action")

type Store struct{ Pool *pgxpool.Pool }
type Threshold struct {
	DueSeconds *int64 `json:"due_seconds"`
}
type Issue struct {
	Description string `json:"description"`
	Severity    string `json:"severity"`
}
type Service struct {
	Summary          string   `json:"summary"`
	CostMinor        *int64   `json:"cost_minor,omitempty"`
	CostCurrency     *string  `json:"cost_currency,omitempty"`
	ResolveIssueIDs  []string `json:"resolve_issue_ids"`
	ReleaseGrounding bool     `json:"release_grounding"`
}

func validText(value string) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) >= 5 && utf8.RuneCountInString(value) <= 2000 && !strings.ContainsRune(value, 0)
}
func (i *Issue) Validate() error {
	i.Description = strings.TrimSpace(i.Description)
	if !validText(i.Description) || (i.Severity != "warning" && i.Severity != "critical") {
		return errors.New("Provide a description of 5–2000 characters and warning or critical severity")
	}
	return nil
}
func (s *Service) Validate() error {
	s.Summary = strings.TrimSpace(s.Summary)
	if (s.CostMinor == nil) != (s.CostCurrency == nil) {
		return errors.New("Cost and currency must be provided together")
	}
	if s.CostMinor != nil && (*s.CostMinor < 0 || *s.CostMinor > 1000000000000 || !regexp.MustCompile(`^[A-Z]{3}$`).MatchString(*s.CostCurrency)) {
		return errors.New("Invalid cost or currency code")
	}
	if !validText(s.Summary) || len(s.ResolveIssueIDs) > 100 {
		return errors.New("Provide a service summary of 5–2000 characters and at most 100 issue IDs")
	}
	seen := map[string]bool{}
	for i, id := range s.ResolveIssueIDs {
		id = strings.ToLower(id)
		if !audit.ValidID(id) || seen[id] {
			return errors.New("Issue IDs must be distinct UUIDs")
		}
		seen[id] = true
		s.ResolveIssueIDs[i] = id
	}
	if s.ResolveIssueIDs == nil {
		s.ResolveIssueIDs = []string{}
	}
	return nil
}
func tenant(user auth.User) (string, error) {
	if user.OrganisationID == nil || (user.Role != auth.FleetManager && user.Role != auth.Pilot && user.Role != auth.MaintenanceTechnician) {
		return "", ErrForbidden
	}
	return *user.OrganisationID, nil
}
func (s *Store) Overview(ctx context.Context, user auth.User, id string, offset int) (json.RawMessage, error) {
	org, err := tenant(user)
	if err != nil {
		return nil, err
	}
	var result json.RawMessage
	err = s.Pool.QueryRow(ctx, `SELECT jsonb_build_object(
 'drone_id',d.id,'status',d.status,'flight_time_seconds',d.flight_time_seconds,'battery_cycles',d.battery_cycles,
 'due_seconds',d.maintenance_due_seconds,'battery_rated_cycles',d.battery_rated_cycles,'battery_alert_fraction',d.battery_alert_fraction,
 'alerts',COALESCE((SELECT jsonb_agg(a ORDER BY a.created_at DESC,a.id) FROM (SELECT * FROM maintenance_alerts WHERE organisation_id=$1 AND drone_id=$2 ORDER BY created_at DESC,id LIMIT 100 OFFSET $3) a),'[]'),
 'issues',COALESCE((SELECT jsonb_agg(i ORDER BY i.created_at DESC,i.id) FROM (SELECT * FROM maintenance_issues WHERE organisation_id=$1 AND drone_id=$2 ORDER BY created_at DESC,id LIMIT 100 OFFSET $3) i),'[]'),
 'retirements',COALESCE((SELECT jsonb_agg(b ORDER BY b.retired_at DESC,b.id) FROM (SELECT id,drone_id,battery_serial,cycles_at_retirement,rated_cycles,reason,retired_at,retired_by FROM battery_retirements WHERE organisation_id=$1 AND drone_id=$2 AND $4 ORDER BY retired_at DESC,id LIMIT 100 OFFSET $3) b),'[]'),
 'services',COALESCE((SELECT jsonb_agg(v ORDER BY v.created_at DESC,v.id) FROM (SELECT * FROM maintenance_services WHERE organisation_id=$1 AND drone_id=$2 AND $4 ORDER BY created_at DESC,id LIMIT 100 OFFSET $3) v),'[]'))
 FROM drones d WHERE d.organisation_id=$1 AND d.id=$2`, org, id, offset, user.Role != auth.Pilot).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return result, err
}
func (s *Store) Notifications(ctx context.Context, user auth.User, offset int) (json.RawMessage, error) {
	org, err := tenant(user)
	if err != nil {
		return nil, err
	}
	var result json.RawMessage
	err = s.Pool.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(n ORDER BY n.created_at DESC,n.id),'[]') FROM
 (SELECT * FROM maintenance_notifications WHERE organisation_id=$1 AND recipient_id=$2 ORDER BY created_at DESC,id LIMIT 100 OFFSET $3) n`, org, user.ID, offset).Scan(&result)
	return result, err
}
func (s *Store) ReadNotification(ctx context.Context, user auth.User, id string) error {
	org, err := tenant(user)
	if err != nil {
		return err
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE maintenance_notifications SET read_at=COALESCE(read_at,clock_timestamp()) WHERE organisation_id=$1 AND recipient_id=$2 AND id=$3`, org, user.ID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// All mutations serialize on the same drone row used by telemetry and mission
// assignment, and share their transaction with the audit recorder.
func (s *Store) Change(ctx context.Context, user auth.User, id string, input any) (string, error) {
	org, err := tenant(user)
	if err != nil {
		return "", err
	}
	if _, ok := input.(Issue); !ok && user.Role != auth.FleetManager && user.Role != auth.MaintenanceTechnician {
		return "", ErrForbidden
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var status string
	var flight, cycles int64
	var due *int64
	err = tx.QueryRow(ctx, `SELECT status,flight_time_seconds,battery_cycles,maintenance_due_seconds FROM drones WHERE organisation_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&status, &flight, &cycles, &due)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	resource, resourceID, action := "drone", id, audit.Action("maintenance_threshold_set")
	var before any = map[string]any{"due_seconds": due}
	switch value := input.(type) {
	case Threshold:
		if value.DueSeconds != nil && *value.DueSeconds <= 0 {
			return "", errors.New("due_seconds must be positive")
		}
		_, err = tx.Exec(ctx, `UPDATE drones SET maintenance_due_seconds=$3 WHERE organisation_id=$1 AND id=$2`, org, id, value.DueSeconds)
	case Issue:
		if err = value.Validate(); err != nil {
			return "", err
		}
		resource, action, before = "maintenance_issue", audit.Created, nil
		err = tx.QueryRow(ctx, `INSERT INTO maintenance_issues(organisation_id,drone_id,reporter_id,description,severity) VALUES($1,$2,$3,$4,$5) RETURNING id::text`, org, id, user.ID, value.Description, value.Severity).Scan(&resourceID)
	case Service:
		if err = value.Validate(); err != nil {
			return "", err
		}
		for _, issueID := range value.ResolveIssueIDs {
			var beforeIssue, afterIssue json.RawMessage
			err = tx.QueryRow(ctx, `SELECT to_jsonb(i) FROM maintenance_issues i WHERE organisation_id=$1 AND drone_id=$2 AND id=$3 AND resolved_at IS NULL`, org, id, issueID).Scan(&beforeIssue)
			if errors.Is(err, pgx.ErrNoRows) {
				return "", ErrNotFound
			}
			if err != nil {
				return "", err
			}
			err = tx.QueryRow(ctx, `UPDATE maintenance_issues i SET resolved_at=clock_timestamp() WHERE organisation_id=$1 AND drone_id=$2 AND id=$3 RETURNING to_jsonb(i)`, org, id, issueID).Scan(&afterIssue)
			if err != nil {
				return "", err
			}
			if err = (audit.PostgresRecorder{}).Record(ctx, tx, audit.Event{OrganisationID: org, ActorID: user.ID, ResourceType: "maintenance_issue", ResourceID: issueID, Action: audit.Updated, Before: beforeIssue, After: afterIssue}); err != nil {
				return "", err
			}
		}
		if _, err = tx.Exec(ctx, `SELECT evaluate_drone_maintenance($1,$2)`, org, id); err != nil {
			return "", err
		}
		if value.ReleaseGrounding {
			var critical bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM maintenance_alerts WHERE organisation_id=$1 AND drone_id=$2 AND severity IN ('critical','emergency') AND resolved_at IS NULL)`, org, id).Scan(&critical)
			if err != nil {
				return "", err
			}
			if critical {
				return "", ErrCritical
			}
			if status == "grounded" {
				if _, err = tx.Exec(ctx, `UPDATE drones SET status='unknown' WHERE organisation_id=$1 AND id=$2`, org, id); err != nil {
					return "", err
				}
				if err = (audit.PostgresRecorder{}).Record(ctx, tx, audit.Event{OrganisationID: org, ActorID: user.ID, ResourceType: "drone", ResourceID: id, Action: "maintenance_released", Before: map[string]string{"status": status}, After: map[string]string{"status": "unknown"}}); err != nil {
					return "", err
				}
			}
		}
		resource, action, before = "maintenance_service", audit.Created, nil
		err = tx.QueryRow(ctx, `INSERT INTO maintenance_services(organisation_id,drone_id,technician_id,summary,flight_time_seconds,battery_cycles,resolved_issue_ids,released_grounding,cost_minor,cost_currency)
   VALUES($1,$2,$3,$4,$5,$6,$7::text[]::uuid[],$8,$9,$10) RETURNING id::text`, org, id, user.ID, value.Summary, flight, cycles, value.ResolveIssueIDs, value.ReleaseGrounding && status == "grounded", value.CostMinor, value.CostCurrency).Scan(&resourceID)
	default:
		return "", errors.New("unsupported maintenance change")
	}
	if err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `SELECT evaluate_drone_maintenance($1,$2)`, org, id); err != nil {
		return "", err
	}
	err = (audit.PostgresRecorder{}).Record(ctx, tx, audit.Event{OrganisationID: org, ActorID: user.ID, ResourceType: resource, ResourceID: resourceID, Action: action, Before: before, After: input})
	if err != nil {
		return "", err
	}
	return resourceID, tx.Commit(ctx)
}
