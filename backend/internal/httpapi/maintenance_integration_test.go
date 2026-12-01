package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/maintenance"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/missions"
)

func TestMaintenanceSchedulingIntegration(t *testing.T) {
	ctx := context.Background()
	pool := newIntegrationPool(t)
	id := func(query string, args ...any) string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, query, args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	org := id(`INSERT INTO organisations(name) VALUES('Maintenance') RETURNING id::text`)
	foreignOrg := id(`INSERT INTO organisations(name) VALUES('Foreign') RETURNING id::text`)
	authStore := &auth.PostgresStore{Pool: pool}
	session := func(tenant, role string) (string, string) {
		uid := id(`INSERT INTO users(organisation_id,name,email,password_hash,role) VALUES(NULLIF($1,'')::uuid,$2,gen_random_uuid()::text||'@test.local','hash',$2) RETURNING id::text`, tenant, role)
		token, err := auth.NewToken()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = authStore.CreateSession(ctx, auth.Credentials{User: auth.User{ID: uid}, PasswordHash: "hash"}, token); err != nil {
			t.Fatal(err)
		}
		return uid, token
	}
	managerID, manager := session(org, "fleet_manager")
	pilotID, pilot := session(org, "pilot")
	otherPilotID, _ := session(org, "pilot")
	_, tech := session(org, "maintenance_technician")
	_, foreign := session(foreignOrg, "fleet_manager")
	_, admin := session("", "system_administrator")
	aircraft := func(serial, model string) string {
		return id(`INSERT INTO drones(organisation_id,name,vendor,model,serial_number,status,last_telemetry_at) VALUES($1,$2,'dji',$3,$2,'available',now()) RETURNING id::text`, org, serial, model)
	}
	source := aircraft("source", "Model A")
	alternate := aircraft("alternate", "Different model")
	exec(`UPDATE drones SET vendor='ardupilot' WHERE id=$1`, alternate)
	stale := aircraft("stale", "Model A")
	exec(`UPDATE drones SET last_telemetry_at=now()-interval '5 minutes' WHERE id=$1`, stale)
	grounded := aircraft("grounded", "Model A")
	exec(`UPDATE drones SET status='grounded' WHERE id=$1`, grounded)
	warned := aircraft("warned", "Model A")
	exec(`UPDATE drones SET maintenance_due_seconds=1,flight_time_seconds=1 WHERE id=$1`, warned)
	store := &maintenance.Store{Pool: pool}
	missionStore := &missions.PostgresStore{Pool: pool, Recorder: audit.PostgresRecorder{}}
	handler, err := NewAuthenticatedHandler(AuthConfig{Store: authStore, Maintenance: store, Missions: missionStore, Origin: "http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, token string, body any, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(string(raw)))
		r.Header.Set("Origin", "http://localhost:5173")
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w
	}
	base := "/drones/" + source + "/maintenance"
	for _, token := range []string{manager, pilot, tech} {
		request("GET", base, token, nil, 200)
	}
	request("GET", base, "", nil, 401)
	request("GET", base, foreign, nil, 404)
	request("GET", base, admin, nil, 403)
	request("PUT", base+"/threshold", pilot, map[string]any{"due_seconds": 3600}, 403)
	request("PUT", base+"/threshold", tech, map[string]any{"due_seconds": 3600}, 204)
	exec(`UPDATE drones SET flight_time_seconds=3600 WHERE id=$1`, source)
	var alerts, notifications int
	count := func() {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM maintenance_alerts WHERE drone_id=$1 AND resolved_at IS NULL),(SELECT count(*) FROM maintenance_notifications WHERE drone_id=$1)`, source).Scan(&alerts, &notifications); err != nil {
			t.Fatal(err)
		}
	}
	count()
	if alerts != 1 || notifications != 2 {
		t.Fatalf("wrong threshold alert fanout %d %d", alerts, notifications)
	}
	exec(`SELECT evaluate_drone_maintenance($1,$2)`, org, source)
	count()
	if alerts != 1 || notifications != 2 {
		t.Fatal("duplicate alerts or notifications")
	}
	request("PUT", base+"/threshold", tech, map[string]any{"due_seconds": 7200}, 204)
	starts := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	ends := starts.Add(time.Hour)
	suggestions := func(missionID string) missions.Alternatives {
		t.Helper()
		path := fmt.Sprintf("/missions/alternatives?drone_id=%s&pilot_id=%s&starts_at=%s&ends_at=%s", source, pilotID, starts.Format(time.RFC3339), ends.Format(time.RFC3339))
		if missionID != "" {
			path += "&mission_id=" + missionID
		}
		w := request("GET", path, manager, nil, 200)
		var result missions.Alternatives
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	query := fmt.Sprintf("/missions/alternatives?drone_id=%s&pilot_id=%s&starts_at=%s&ends_at=%s", source, pilotID, starts.Format(time.RFC3339), ends.Format(time.RFC3339))
	request("GET", query, foreign, nil, 404)
	request("GET", query, tech, nil, 403)
	request("GET", query+"&pilot_id="+pilotID, manager, nil, 400)
	request("GET", query+"&unknown=yes", manager, nil, 400)
	request("GET", base+"?offset=-1", manager, nil, 400)
	candidates := suggestions("")
	if !candidates.PilotAvailable || len(candidates.Drones) != 1 || candidates.Drones[0].ID != alternate {
		t.Fatalf("wrong compatible candidates: %+v", candidates)
	}
	input := missions.Input{DroneID: alternate, PilotID: pilotID, Location: "Survey", StartsAt: starts, EndsAt: ends}
	scheduled := request("POST", "/missions", manager, input, 201)
	var mission struct {
		Mission missions.Mission `json:"mission"`
	}
	json.Unmarshal(scheduled.Body.Bytes(), &mission)
	candidates = suggestions("")
	if candidates.PilotAvailable || len(candidates.Drones) != 0 {
		t.Fatal("busy pilot received alternatives")
	}
	candidates = suggestions(mission.Mission.ID)
	if !candidates.PilotAvailable || len(candidates.Drones) != 1 {
		t.Fatal("editing failed to exclude own booking")
	}
	request("POST", "/missions", manager, input, 409)
	// A free pilot cannot make an already booked aircraft available.
	otherQuery := strings.Replace(query, "pilot_id="+pilotID, "pilot_id="+otherPilotID, 1)
	var otherCandidates missions.Alternatives
	json.Unmarshal(request("GET", otherQuery, manager, nil, 200).Body.Bytes(), &otherCandidates)
	if !otherCandidates.PilotAvailable || len(otherCandidates.Drones) != 0 {
		t.Fatal("booked aircraft suggested to another pilot")
	}
	request("GET", otherQuery, pilot, nil, 403)
	// Adjacent half-open windows are bookable by the same pilot and aircraft.
	adjacent := input
	adjacent.StartsAt, adjacent.EndsAt = ends, ends.Add(time.Hour)
	request("POST", "/missions", manager, adjacent, 201)
	request("PUT", "/missions/"+mission.Mission.ID, manager, input, 200)
	request("POST", "/missions/"+mission.Mission.ID+"/cancel", pilot, nil, 204)
	if len(suggestions("").Drones) != 1 {
		t.Fatal("cancelled booking still blocks alternatives")
	}
	// A critical report grounds the original aircraft and immediately blocks Save.
	issueResponse := request("POST", base+"/issues", pilot, maintenance.Issue{Description: "Motor vibration detected", Severity: "critical"}, 201)
	var issue struct {
		ID string `json:"id"`
	}
	json.Unmarshal(issueResponse.Body.Bytes(), &issue)
	input.DroneID = source
	request("POST", "/missions", manager, input, 409)
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM drones WHERE id=$1`, source).Scan(&status); err != nil || status != "grounded" {
		t.Fatal("critical report failed to ground", err)
	}
	request("POST", base+"/services", pilot, maintenance.Service{Summary: "Inspection complete"}, 403)
	request("POST", base+"/services", tech, maintenance.Service{Summary: "Inspection complete", ReleaseGrounding: true}, 409)
	request("POST", base+"/services", foreign, maintenance.Service{Summary: "Inspection complete"}, 404)
	request("POST", base+"/services", tech, maintenance.Service{Summary: "Replaced motor and checked vibration", ResolveIssueIDs: []string{issue.ID}, ReleaseGrounding: true}, 201)
	if err := pool.QueryRow(ctx, `SELECT status FROM drones WHERE id=$1`, source).Scan(&status); err != nil || status != "unknown" {
		t.Fatal("release falsely marked available", err)
	}
	request("POST", "/missions", manager, input, 201)
	// Live fault changes are detected without a notification consumer. Clearing
	// faults resolves alerts, while only service release clears the safety latch.
	exec(`UPDATE drones SET fault_flags=ARRAY['IMU'] WHERE id=$1`, source)
	request("POST", base+"/services", tech, maintenance.Service{Summary: "Inspection complete", ReleaseGrounding: true}, 409)
	exec(`UPDATE drones SET fault_flags='{}' WHERE id=$1`, source)
	if err := pool.QueryRow(ctx, `SELECT status FROM drones WHERE id=$1`, source).Scan(&status); err != nil || status != "grounded" {
		t.Fatal("clearing fault automatically released grounding", err)
	}
	request("POST", base+"/services", tech, maintenance.Service{Summary: "Verified sensor operation", ReleaseGrounding: true}, 201)
	// Ratings use known cycle provenance and updates trigger evaluation immediately.
	exec(`UPDATE drones SET battery_cycles=80,battery_rated_cycles=100,battery_alert_fraction=0.8,battery_cycles_source='manual' WHERE id=$1`, source)
	count()
	if alerts != 1 {
		t.Fatal("battery threshold not evaluated")
	}
	inbox := request("GET", "/maintenance/notifications", manager, nil, 200)
	var page struct {
		Notifications []struct {
			ID string `json:"id"`
		} `json:"notifications"`
	}
	json.Unmarshal(inbox.Body.Bytes(), &page)
	if len(page.Notifications) == 0 {
		t.Fatal("empty manager inbox")
	}
	notification := page.Notifications[0].ID
	request("POST", "/maintenance/notifications/"+notification+"/read", pilot, nil, 404)
	request("POST", "/maintenance/notifications/"+notification+"/read", manager, nil, 204)
	request("POST", "/maintenance/notifications/"+notification+"/read", manager, nil, 204)
	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE organisation_id=$1 AND actor_id=$2 AND resource_type='mission'`, org, managerID).Scan(&auditCount); err != nil || auditCount == 0 {
		t.Fatal("mission audit missing", err)
	}
	// Failure of audit storage rolls back issue, grounding and inbox delivery.
	exec(`CREATE FUNCTION reject_maintenance_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test audit failure'; END $$`)
	exec(`CREATE TRIGGER reject_maintenance_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION reject_maintenance_audit()`)
	request("POST", base+"/issues", pilot, maintenance.Issue{Description: "Another critical motor report", Severity: "critical"}, 503)
	if err := pool.QueryRow(ctx, `SELECT status FROM drones WHERE id=$1`, source).Scan(&status); err != nil || status != "unknown" {
		t.Fatal("failed audit left a partial grounding", err)
	}
	exec(`DROP TRIGGER reject_maintenance_audit ON audit_events`)
	exec(`DELETE FROM organisations WHERE id=$1`, org)
}
