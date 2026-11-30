// Package administration manages tenant accounts and organisations transactionally.
package administration

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
)

var ErrInvalid = errors.New("Invalid administration request")
var ErrConflict = errors.New("Account change conflicts with an existing record or active mission")
var ErrNotFound = errors.New("Record not found")
var ErrInvitation = errors.New("Invitation is invalid or expired")
var ErrForbidden = errors.New("Administration access is forbidden")

type Store struct {
	Pool   *pgxpool.Pool
	Mailer *Mailer
}
type Organisation struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Account struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Role   auth.Role `json:"role"`
	Active bool      `json:"is_active"`
}
type NewAccount struct {
	Name  string    `json:"name"`
	Email string    `json:"email"`
	Role  auth.Role `json:"role"`
}
type Invitation struct {
	Account   Account `json:"account"`
	Token     string  `json:"invitation_token"`
	EmailSent bool    `json:"email_sent"`
}
type NewOrganisation struct {
	Name    string     `json:"name"`
	Manager NewAccount `json:"manager"`
}
type OrganisationResult struct {
	Organisation Organisation `json:"organisation"`
	Invitation   Invitation   `json:"invitation"`
}
type Change struct {
	Role   *auth.Role `json:"role"`
	Active *bool      `json:"is_active"`
}

func name(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) < 1 || utf8.RuneCountInString(s) > 200 {
		return "", ErrInvalid
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", ErrInvalid
		}
	}
	return s, nil
}
func tenantRole(r auth.Role) bool { return r.Valid() && r != auth.SystemAdministrator }
func (n *NewAccount) validate() error {
	var err error
	n.Name, err = name(n.Name)
	if err != nil {
		return err
	}
	n.Email, err = auth.NormalizeEmail(n.Email)
	if err != nil || !tenantRole(n.Role) {
		return ErrInvalid
	}
	return nil
}

const accountColumns = `id::text,name,email,role,is_active`

func scanAccount(row pgx.Row) (Account, error) {
	var a Account
	err := row.Scan(&a.ID, &a.Name, &a.Email, &a.Role, &a.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return a, err
}
func event(ctx context.Context, tx pgx.Tx, org, actor, kind, id string, action audit.Action, before, after any) error {
	return (audit.PostgresRecorder{}).Record(ctx, tx, audit.Event{OrganisationID: org, ActorID: actor, ResourceType: kind, ResourceID: id, Action: action, Before: before, After: after})
}

// Lock and recheck actor inside mutations so concurrent deactivation/role changes cannot grant stale access.
func lockActor(ctx context.Context, tx pgx.Tx, actor auth.User, role auth.Role) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT is_active AND role=$2 AND organisation_id IS NOT DISTINCT FROM $3::uuid FROM users WHERE id=$1 FOR UPDATE`, actor.ID, role, actor.OrganisationID).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !ok {
		return ErrForbidden
	}
	return err
}
func managerTx(ctx context.Context, tx pgx.Tx, actor auth.User) error {
	if actor.Role != auth.FleetManager || actor.OrganisationID == nil {
		return ErrForbidden
	}
	var id string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM organisations WHERE id=$1 FOR NO KEY UPDATE`, *actor.OrganisationID).Scan(&id); err != nil {
		return err
	}
	return lockActor(ctx, tx, actor, auth.FleetManager)
}
func (s Store) Organisations(ctx context.Context, actor auth.User) ([]Organisation, error) {
	if actor.Role != auth.SystemAdministrator {
		return nil, ErrForbidden
	}
	rows, err := s.Pool.Query(ctx, `SELECT id::text,name FROM organisations ORDER BY name,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Organisation{}
	for rows.Next() {
		var o Organisation
		if err := rows.Scan(&o.ID, &o.Name); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
func (s Store) Accounts(ctx context.Context, actor auth.User) ([]Account, error) {
	if actor.Role != auth.FleetManager || actor.OrganisationID == nil {
		return nil, ErrForbidden
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+accountColumns+` FROM users WHERE organisation_id=$1 ORDER BY name,id`, *actor.OrganisationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func invite(ctx context.Context, tx pgx.Tx, org, actor string, n NewAccount) (Invitation, error) {
	var result Invitation
	token, err := auth.NewToken()
	if err != nil {
		return result, err
	} // Invalid bcrypt hash cannot be used to log in.
	a, err := scanAccount(tx.QueryRow(ctx, `INSERT INTO users(organisation_id,name,email,role,password_hash,is_active) VALUES($1,$2,$3,$4,'invitation-pending',false) RETURNING `+accountColumns, org, n.Name, n.Email, n.Role))
	if err != nil {
		return result, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO account_invitations(user_id,token_hash) VALUES($1,$2)`, a.ID, auth.TokenHash(token)); err != nil {
		return result, err
	}
	if err = event(ctx, tx, org, actor, "user", a.ID, audit.Created, nil, a); err != nil {
		return result, err
	}
	return Invitation{Account: a, Token: token}, nil
}
func (s Store) CreateOrganisation(ctx context.Context, actor auth.User, n NewOrganisation) (OrganisationResult, error) {
	var result OrganisationResult
	if actor.Role != auth.SystemAdministrator {
		return result, ErrForbidden
	}
	var err error
	n.Name, err = name(n.Name)
	if err != nil {
		return result, err
	}
	n.Manager.Role = auth.FleetManager
	if err = n.Manager.validate(); err != nil {
		return result, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	if err = lockActor(ctx, tx, actor, auth.SystemAdministrator); err != nil {
		return result, err
	}
	o := Organisation{Name: n.Name}
	if err = tx.QueryRow(ctx, `INSERT INTO organisations(name) VALUES($1) RETURNING id::text`, n.Name).Scan(&o.ID); err != nil {
		return result, err
	}
	if err = event(ctx, tx, o.ID, actor.ID, "organisation", o.ID, audit.Created, nil, o); err != nil {
		return result, err
	}
	i, err := invite(ctx, tx, o.ID, actor.ID, n.Manager)
	if err != nil {
		return result, err
	}
	return OrganisationResult{o, i}, tx.Commit(ctx)
}
func (s Store) DeleteOrganisation(ctx context.Context, actor auth.User, id string) error {
	if actor.Role != auth.SystemAdministrator {
		return ErrForbidden
	}
	if !audit.ValidID(id) {
		return ErrInvalid
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockActor(ctx, tx, actor, auth.SystemAdministrator); err != nil {
		return err
	}
	o := Organisation{ID: id}
	if err = tx.QueryRow(ctx, `SELECT name FROM organisations WHERE id=$1 FOR UPDATE`, id).Scan(&o.Name); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err = event(ctx, tx, id, actor.ID, "organisation", id, audit.Deleted, o, nil); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM organisations WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s Store) CreateAccount(ctx context.Context, actor auth.User, n NewAccount) (Invitation, error) {
	var result Invitation
	if err := n.validate(); err != nil {
		return result, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	if err = managerTx(ctx, tx, actor); err != nil {
		return result, err
	}
	result, err = invite(ctx, tx, *actor.OrganisationID, actor.ID, n)
	if err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}
func (s Store) UpdateAccount(ctx context.Context, actor auth.User, id string, c Change) (Account, error) {
	var result Account
	if !audit.ValidID(id) || c.Role == nil && c.Active == nil || c.Role != nil && !tenantRole(*c.Role) || c.Active != nil && *c.Active {
		return result, ErrInvalid
	}
	if id == actor.ID {
		return result, ErrConflict
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	if err = managerTx(ctx, tx, actor); err != nil {
		return result, err
	}
	org := *actor.OrganisationID
	before, err := scanAccount(tx.QueryRow(ctx, `SELECT `+accountColumns+` FROM users WHERE organisation_id=$1 AND id=$2 FOR UPDATE`, org, id))
	if err != nil {
		return result, err
	}
	after := before
	if c.Role != nil {
		after.Role = *c.Role
	}
	if c.Active != nil {
		after.Active = *c.Active
	}
	if before.Role == auth.Pilot && (after.Role != auth.Pilot || !after.Active) {
		var booked bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM missions WHERE organisation_id=$1 AND pilot_id=$2 AND cancelled_at IS NULL AND ends_at>now())`, org, id).Scan(&booked); err != nil {
			return result, err
		}
		if booked {
			return result, ErrConflict
		}
	}
	if c.Active != nil {
		if _, err = tx.Exec(ctx, `DELETE FROM account_invitations WHERE user_id=$1`, id); err != nil {
			return result, err
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE users SET role=$1,is_active=$2 WHERE organisation_id=$3 AND id=$4`, after.Role, after.Active, org, id); err != nil {
		return result, err
	}
	if err = event(ctx, tx, org, actor.ID, "user", id, audit.Updated, before, after); err != nil {
		return result, err
	}
	return after, tx.Commit(ctx)
}
func (s Store) Redeem(ctx context.Context, token, password string) error {
	if !auth.ValidToken(token) {
		return ErrInvitation
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return ErrInvalid
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var id, org string
	err = tx.QueryRow(ctx, `SELECT u.id::text,u.organisation_id::text FROM users u JOIN account_invitations i ON i.user_id=u.id WHERE i.token_hash=$1 AND i.expires_at>now() AND NOT u.is_active AND u.password_hash='invitation-pending' FOR UPDATE OF u`, auth.TokenHash(token)).Scan(&id, &org)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvitation
	}
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM account_invitations WHERE user_id=$1 AND token_hash=$2 AND expires_at>now()`, id, auth.TokenHash(token))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrInvitation
	}
	before, err := scanAccount(tx.QueryRow(ctx, `SELECT `+accountColumns+` FROM users WHERE id=$1`, id))
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE users SET is_active=true,password_hash=$1 WHERE id=$2`, hash, id); err != nil {
		return err
	}
	after := before
	after.Active = true
	if err = event(ctx, tx, org, id, "user", id, audit.Updated, before, after); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
