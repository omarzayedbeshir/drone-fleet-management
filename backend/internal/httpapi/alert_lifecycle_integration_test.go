package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/missions"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/maintenance"
)

func TestAlertLifecycleNotificationIntegration(t *testing.T) {
	ctx := context.Background()
	pool := newIntegrationPool(t)
	scalar := func(q string, args ...any) string {
		t.Helper()
		var v string
		if err := pool.QueryRow(ctx, q, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	org := scalar(`INSERT INTO organisations(name) VALUES('Lifecycle') RETURNING id::text`)
	otherOrg := scalar(`INSERT INTO organisations(name) VALUES('Other') RETURNING id::text`)
	authStore := &auth.PostgresStore{Pool: pool}
	session := func(tenant, role string) (string, string) {
		uid := scalar(`INSERT INTO users(organisation_id,name,email,password_hash,role) VALUES($1,$2,gen_random_uuid()::text||'@test.local','hash',$2) RETURNING id::text`, tenant, role)
		token, err := auth.NewToken()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = authStore.CreateSession(ctx, auth.Credentials{User: auth.User{ID: uid}, PasswordHash: "hash"}, token); err != nil {
			t.Fatal(err)
		}
		return uid, token
	}
	_, manager := session(org, "fleet_manager")
	techID, tech := session(org, "maintenance_technician")
	pilotID, pilot := session(org, "pilot")
	_, foreign := session(otherOrg, "fleet_manager")
	drone := scalar(`INSERT INTO drones(organisation_id,name,vendor,model,serial_number,status,battery_cycles,battery_rated_cycles) VALUES($1,'D','dji','M','D','available',10,100) RETURNING id::text`, org)
	handler, err := NewAuthenticatedHandler(AuthConfig{Store: authStore, Maintenance: &maintenance.Store{Pool: pool}, Origin: "http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, token string, body any, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(string(raw)))
		r.Header.Set("Origin", "http://localhost:5173")
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w
	}
	future := scalar(`INSERT INTO missions(organisation_id,drone_id,pilot_id,location,starts_at,ends_at) VALUES($1,$2,$3,'Future',now()+interval '1 hour',now()+interval '2 hours') RETURNING id::text`, org, drone, pilotID)
	running := scalar(`INSERT INTO missions(organisation_id,drone_id,pilot_id,location,starts_at,ends_at) VALUES($1,$2,$3,'Running',now()-interval '10 minutes',now()+interval '10 minutes') RETURNING id::text`, org, drone, pilotID)
	past := scalar(`INSERT INTO missions(organisation_id,drone_id,pilot_id,location,starts_at,ends_at) VALUES($1,$2,$3,'Past',now()-interval '2 hours',now()-interval '1 hour') RETURNING id::text`, org, drone, pilotID)
	create := func(severity string) string {
		t.Helper()
		w := request("POST", "/maintenance/alerts", tech, map[string]any{"drone_id": drone, "title": "Motor inspection", "description": "Investigate vibration", "severity": severity}, 201)
		var v struct {
			Alert maintenanceAlert `json:"alert"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v.Alert.ID
	}
	alert := create("emergency")
	if scalar(`SELECT status FROM drones WHERE id=$1`, drone) != "grounded" {
		t.Fatal("emergency did not ground")
	}
	if scalar(`SELECT count(*)::text FROM missions WHERE id=$1 AND cancelled_at IS NOT NULL`, future) != "1" {
		t.Fatal("upcoming mission not cancelled")
	}
	if scalar(`SELECT count(*)::text FROM missions WHERE id IN ($1::uuid,$2::uuid) AND cancelled_at IS NOT NULL`, running, past) != "0" {
		t.Fatal("running or historical mission cancelled")
	}
	if scalar(`SELECT count(*)::text FROM audit_events WHERE resource_id=$1 AND action='cancelled' AND after_data->>'reason'='drone_grounded'`, future) != "1" {
		t.Fatal("automatic cancellation audit missing")
	}
	exec(`UPDATE drones SET status='grounded' WHERE id=$1`, drone)
	if scalar(`SELECT count(*)::text FROM audit_events WHERE resource_id=$1 AND action='cancelled'`, future) != "1" {
		t.Fatal("repeated grounding duplicated cancellation")
	}
	count := func() string {
		return scalar(`SELECT count(*)::text FROM maintenance_notifications WHERE alert_id=$1`, alert)
	}
	if count() != "3" {
		t.Fatal("initial emergency notification fanout", count())
	}
	notice := scalar(`SELECT id::text FROM maintenance_notifications WHERE alert_id=$1 AND recipient_id=$2`, alert, techID)
	request("POST", "/maintenance/notifications/"+notice+"/read", tech, nil, 204)
	if scalar(`SELECT status FROM maintenance_alerts WHERE id=$1`, alert) != "open" {
		t.Fatal("reading acknowledged alert")
	}
	exec(`UPDATE maintenance_alerts SET created_at=now()-interval '16 minutes' WHERE id=$1`, alert)
	for i := 0; i < 2; i++ {
		if err := escalateMaintenance(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	if count() != "6" {
		t.Fatal("first escalation duplicate or missing delivery", count())
	}
	exec(`UPDATE maintenance_alerts SET created_at=now()-interval '31 minutes' WHERE id=$1`, alert)
	if err := escalateMaintenance(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if count() != "9" {
		t.Fatal("second escalation missing", count())
	}
	request("POST", "/maintenance/alerts/"+alert+"/acknowledge", foreign, nil, 404)
	request("POST", "/maintenance/alerts/"+alert+"/acknowledge", pilot, nil, 403)
	request("POST", "/maintenance/alerts/bad/acknowledge", tech, nil, 400)
	request("POST", "/maintenance/alerts/"+alert+"/acknowledge", tech, nil, 200)
	request("POST", "/maintenance/alerts/"+alert+"/acknowledge", tech, nil, 200)
	if scalar(`SELECT acknowledged_by::text FROM maintenance_alerts WHERE id=$1`, alert) != techID {
		t.Fatal("ack actor missing")
	}
	if scalar(`SELECT count(*)::text FROM maintenance_notifications WHERE alert_id=$1 AND read_at IS NOT NULL`, alert) != "1" {
		t.Fatal("ack changed notification read state")
	}
	request("POST", "/drones/"+drone+"/maintenance/services", tech, maintenance.Service{Summary: "Inspection complete", ReleaseGrounding: true}, 409)
	request("POST", "/maintenance/alerts/"+alert+"/resolve", tech, nil, 204)
	request("POST", "/drones/"+drone+"/maintenance/services", tech, maintenance.Service{Summary: "Inspected and repaired motor", ReleaseGrounding: true}, 201)
	if scalar(`SELECT status FROM drones WHERE id=$1`, drone) != "unknown" {
		t.Fatal("service did not release")
	}
	if scalar(`SELECT count(*)::text FROM missions WHERE id=$1 AND cancelled_at IS NOT NULL`, future) != "1" {
		t.Fatal("release resurrected cancelled booking")
	}
	// Acknowledgement before either deadline suppresses both escalations.
	acknowledged := create("critical")
	request("POST", "/maintenance/alerts/"+acknowledged+"/acknowledge", manager, nil, 200)
	exec(`UPDATE maintenance_alerts SET created_at=now()-interval '31 minutes' WHERE id=$1`, acknowledged)
	warning := create("warning")
	exec(`UPDATE maintenance_alerts SET created_at=now()-interval '31 minutes' WHERE id=$1`, warning)
	if err := escalateMaintenance(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if scalar(`SELECT sum(escalation_level)::text FROM maintenance_alerts WHERE id IN ($1::uuid,$2::uuid)`, acknowledged, warning) != "0" {
		t.Fatal("warning or acknowledged alert escalated")
	}
	// Inbox failure must roll back the escalation level, making retry possible.
	pending := create("critical")
	exec(`UPDATE maintenance_alerts SET created_at=now()-interval '16 minutes' WHERE id=$1`, pending)
	exec(`CREATE FUNCTION fail_inbox() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test inbox failure'; END $$`)
	exec(`CREATE TRIGGER fail_inbox BEFORE INSERT ON maintenance_notifications FOR EACH ROW EXECUTE FUNCTION fail_inbox()`)
	if err := escalateMaintenance(ctx, pool); err == nil {
		t.Fatal("inbox failure accepted")
	}
	if scalar(`SELECT escalation_level::text FROM maintenance_alerts WHERE id=$1`, pending) != "0" {
		t.Fatal("failed delivery advanced escalation")
	}
	exec(`DROP TRIGGER fail_inbox ON maintenance_notifications`)
	if err := escalateMaintenance(ctx, pool); err != nil {
		t.Fatal(err)
	}
	// Retirement uses current counters and is tenant scoped and immutable.
	path := "/drones/" + drone + "/battery-retirements"
	request("POST", path, tech, map[string]string{"battery_serial": "B-01", "reason": "Capacity loss confirmed"}, 201)
	request("POST", path, tech, map[string]string{"battery_serial": "B-01", "reason": "Capacity loss confirmed"}, 409)
	request("GET", path, foreign, nil, 404)
	request("POST", path, pilot, map[string]string{}, 403)
	request("GET", path+"?offset=-1", tech, nil, 400)
	if scalar(`SELECT cycles_at_retirement::text FROM battery_retirements WHERE drone_id=$1`, drone) != "10" {
		t.Fatal("retirement lost counter snapshot")
	}
	if _, err := pool.Exec(ctx, `UPDATE battery_retirements SET reason='Changed reason' WHERE drone_id=$1`, drone); err == nil {
		t.Fatal("retirement history mutable")
	}
	// Verify audit attribution on acknowledgement, not the system principal.
	if scalar(`SELECT count(*)::text FROM audit_events WHERE resource_id=$1 AND actor_id=$2 AND after_data->>'status'='acknowledged'`, alert, techID) != "1" {
		t.Fatal("ack audit incorrect")
	}
}

func TestGroundingCancellationRollback(t *testing.T) {
	ctx := context.Background()
	pool := newIntegrationPool(t)
	var org, drone, pilot, mission string
	queries := []struct {
		q    string
		args []any
		out  *string
	}{
		{`INSERT INTO organisations(name) VALUES('Rollback') RETURNING id::text`, nil, &org},
	}
	for _, v := range queries {
		if err := pool.QueryRow(ctx, v.q, v.args...).Scan(v.out); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `INSERT INTO drones(organisation_id,name,vendor,model,serial_number,status) VALUES($1,'D','dji','M','D','available') RETURNING id::text`, org).Scan(&drone); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users(organisation_id,name,email,password_hash,role) VALUES($1,'P','rollback@test.local','hash','pilot') RETURNING id::text`, org).Scan(&pilot); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO missions(organisation_id,drone_id,pilot_id,location,starts_at,ends_at) VALUES($1,$2,$3,'F',now()+interval '1 hour',now()+interval '2 hours') RETURNING id::text`, org, drone, pilot).Scan(&mission); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `CREATE FUNCTION fail_cancel_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.resource_type='mission' THEN RAISE EXCEPTION 'test cancellation audit'; END IF; RETURN NEW; END $$; CREATE TRIGGER fail_cancel_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION fail_cancel_audit()`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE drones SET fault_flags=ARRAY['MOTOR'] WHERE id=$1`, drone); err == nil {
		t.Fatal("failed cancellation audit accepted")
	}
	var status string
	var cancelled *time.Time
	if err = pool.QueryRow(ctx, `SELECT d.status,m.cancelled_at FROM drones d JOIN missions m ON m.drone_id=d.id WHERE m.id=$1`, mission).Scan(&status, &cancelled); err != nil {
		t.Fatal(err)
	}
	if status != "available" || cancelled != nil {
		t.Fatal(fmt.Sprintf("partial grounding: %s %v", status, cancelled))
	}
}

func TestGroundingUpgradeAndConcurrentEdit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool := newIntegrationPool(t, "000016_maintenance.sql")
	scalar := func(q string, args ...any) string {
		t.Helper()
		var v string
		if err := pool.QueryRow(ctx, q, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	org := scalar(`INSERT INTO organisations(name) VALUES('Upgrade') RETURNING id::text`)
	drone := scalar(`INSERT INTO drones(organisation_id,name,vendor,model,serial_number,status) VALUES($1,'D','dji','M','D','available') RETURNING id::text`, org)
	pilot := scalar(`INSERT INTO users(organisation_id,name,email,password_hash,role) VALUES($1,'P','upgrade@test.local','hash','pilot') RETURNING id::text`, org)
	start := time.Now().UTC().Add(time.Hour)
	end := start.Add(time.Hour)
	mission := scalar(`INSERT INTO missions(organisation_id,drone_id,pilot_id,location,starts_at,ends_at) VALUES($1,$2,$3,'F',$4,$5) RETURNING id::text`, org, drone, pilot, start, end)
	exec(`UPDATE drones SET status='grounded' WHERE id=$1`, drone)
	migration, err := os.ReadFile(filepath.Join("..", "..", "migrations", "000017_grounded_mission_cancellation.sql"))
	if err != nil {
		t.Fatal(err)
	}
	exec(string(migration))
	if scalar(`SELECT count(*)::text FROM missions WHERE id=$1 AND cancelled_at IS NOT NULL`, mission) != "1" {
		t.Fatal("upgrade missed grounded aircraft")
	}
	exec(`UPDATE drones SET status='available' WHERE id=$1`, drone)
	mission = scalar(`INSERT INTO missions(organisation_id,drone_id,pilot_id,location,starts_at,ends_at) VALUES($1,$2,$3,'F',$4,$5) RETURNING id::text`, org, drone, pilot, start, end)
	grounding, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer grounding.Rollback(context.Background())
	if _, err = grounding.Exec(ctx, `SELECT id FROM drones WHERE id=$1 FOR UPDATE`, drone); err != nil {
		t.Fatal(err)
	}
	var blocker int32
	if err = grounding.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&blocker); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	store := missions.PostgresStore{Pool: pool, Recorder: audit.PostgresRecorder{}}
	go func() {
		_, err := store.Save(ctx, auth.User{ID: pilot, OrganisationID: &org, Role: auth.Pilot}, mission, missions.Input{DroneID: drone, PilotID: pilot, Location: "Edited", StartsAt: start, EndsAt: end})
		result <- err
	}()
	// Wait for the editor to block on the aircraft lock, rather than relying on a sleep.
	for {
		var blocked bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))`, blocker).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if _, err = grounding.Exec(ctx, `UPDATE drones SET status='grounded' WHERE id=$1`, drone); err != nil {
		t.Fatal("grounding deadlocked with editor", err)
	}
	if err = grounding.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-result; err != missions.ErrCancelled {
		t.Fatalf("editor did not observe automatic cancellation: %v", err)
	}
}
