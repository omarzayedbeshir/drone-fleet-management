package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/administration"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/aipolicy"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/reports"
)

func TestHamzaAdministrationAndReportsIntegration(t *testing.T) {
	ctx := context.Background()
	pool := newIntegrationPool(t)
	store := &auth.PostgresStore{Pool: pool}
	session := func(role auth.Role, org *string) (*http.Cookie, string) {
		t.Helper()
		token, _ := auth.NewToken()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO users(organisation_id,name,email,password_hash,role) VALUES($1,'Fixture',$2,'fixture-hash',$3) RETURNING id::text`, org, strings.ToLower(token)+"@example.test", role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := store.CreateSession(ctx, auth.Credentials{User: auth.User{ID: id}, PasswordHash: "fixture-hash"}, token); err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: cookieName, Value: token}, id
	}
	admin, _ := session(auth.SystemAdministrator, nil)
	h, err := NewAuthenticatedHandler(AuthConfig{Store: store, AISettings: &aipolicy.Store{Pool: pool}, Administration: &administration.Store{Pool: pool}, Reports: &reports.Store{Pool: pool}, Origin: "http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	req := func(method, path, body string, c *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		r.Header.Set("Origin", "http://localhost:5173")
		r.Header.Set("Content-Type", "application/json")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	w := req("POST", "/organisations", `{"name":"Hamza test","manager":{"name":"Initial manager","email":"manager-hamza@example.test"}}`, admin, 201)
	var created administration.OrganisationResult
	if err = json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	org := created.Organisation.ID
	redeem, _ := json.Marshal(map[string]string{"token": created.Invitation.Token, "password": "example-password-123"})
	req("POST", "/auth/invitation", string(redeem), nil, 204)
	req("POST", "/auth/invitation", string(redeem), nil, 400)
	login := req("POST", "/auth/login", `{"email":"manager-hamza@example.test","password":"example-password-123"}`, nil, 200)
	manager := login.Result().Cookies()[0]
	otherOrg := ""
	if err = pool.QueryRow(ctx, `INSERT INTO organisations(name) VALUES('Other') RETURNING id::text`).Scan(&otherOrg); err != nil {
		t.Fatal(err)
	}
	other, otherID := session(auth.FleetManager, &otherOrg)
	pilot, _ := session(auth.Pilot, &org)
	req("GET", "/organisations", "", manager, 403)
	req("GET", "/ai-settings", "", pilot, 403)
	req("PUT", "/ai-settings", `{"enabled":false,"organisation_id":"`+otherOrg+`"}`, manager, 400)
	req("PUT", "/ai-settings", `{"enabled":false}`, manager, 204)
	if w = req("GET", "/ai-settings", "", manager, 200); !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Fatal("AI preference not saved")
	}
	if w = req("GET", "/ai-settings", "", other, 200); !strings.Contains(w.Body.String(), `"enabled":true`) {
		t.Fatal("AI preference crossed tenants")
	}
	req("GET", "/users", "", pilot, 403)
	req("POST", "/users", `{"name":"Bad","email":"bad@example.test","role":"system_administrator"}`, manager, 400)
	w = req("POST", "/users", `{"name":"New pilot","email":"pilot-hamza@example.test","role":"pilot"}`, manager, 201)
	var invited administration.Invitation
	if err = json.Unmarshal(w.Body.Bytes(), &invited); err != nil {
		t.Fatal(err)
	}
	if invited.Account.Active {
		t.Fatal("Pending account active")
	}
	req("PATCH", "/users/"+otherID, `{"role":"pilot"}`, manager, 404)
	req("PATCH", "/users/"+invited.Account.ID, `{"role":"maintenance_technician"}`, manager, 200)
	req("PATCH", "/users/"+invited.Account.ID, `{"is_active":false}`, manager, 200)
	revoked, _ := json.Marshal(map[string]string{"token": invited.Token, "password": "example-password-123"})
	req("POST", "/auth/invitation", string(revoked), nil, 400)
	w = req("GET", "/users", "", manager, 200)
	if strings.Contains(w.Body.String(), otherID) || strings.Contains(w.Body.String(), invited.Token) {
		t.Fatal("User list leaked tenant or invitation")
	}
	for i, o := range []string{org, otherOrg} {
		names := []string{"VISIBLE-A", "PRIVATE-B"}
		if _, err = pool.Exec(ctx, `INSERT INTO drones(organisation_id,name,vendor,model,serial_number) VALUES($1,$2,'dji','Test','H1')`, o, names[i]); err != nil {
			t.Fatal(err)
		}
	}
	w = req("GET", "/reports/fleet/csv", "", manager, 200)
	if !strings.Contains(w.Body.String(), "VISIBLE-A") || strings.Contains(w.Body.String(), "PRIVATE-B") {
		t.Fatal("Report scope incorrect")
	}
	w = req("GET", "/reports/fleet/pdf", "", manager, 200)
	if !strings.HasPrefix(w.Body.String(), "%PDF") || strings.Contains(w.Body.String(), "PRIVATE-B") {
		t.Fatal("PDF incorrect")
	}
	req("GET", "/reports/missions/csv", "", manager, 200)
	for i, o := range []string{org, otherOrg} {
		marker := []string{"LOCAL-SERVICE", "FOREIGN-SERVICE"}[i]
		var actor string
		if err = pool.QueryRow(ctx, `SELECT id::text FROM users WHERE organisation_id=$1 ORDER BY id LIMIT 1`, o).Scan(&actor); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO maintenance_services(organisation_id,drone_id,technician_id,summary,flight_time_seconds,battery_cycles,released_grounding,cost_minor,cost_currency) SELECT $1,id,$2,$3,0,0,false,1500,'EGP' FROM drones WHERE organisation_id=$1`, o, actor, marker); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO maintenance_alerts(organisation_id,drone_id,code,severity,message) SELECT $1,id,'manual:'||$2,'warning',$2 FROM drones WHERE organisation_id=$1`, o, marker); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO battery_retirements(organisation_id,drone_id,battery_serial,cycles_at_retirement,reason,retired_by) SELECT $1,id,$3,0,$3,$2 FROM drones WHERE organisation_id=$1`, o, actor, marker); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"maintenance", "alerts", "battery-retirements"} {
		for _, format := range []string{"csv", "pdf", "json"} {
			path := "/reports/" + kind + "/" + format
			w = req("GET", path, "", manager, 200)
			if !strings.Contains(w.Body.String(), "LOCAL-SERVICE") || strings.Contains(w.Body.String(), "FOREIGN-SERVICE") {
				t.Fatalf("report %s is missing local data or leaks another tenant", path)
			}
			req("GET", path, "", pilot, 403)
		}
	}
	req("GET", "/reports/fleet/csv", "", pilot, 403)
	req("GET", "/reports/fleet/csv", "", admin, 403)
	req("GET", "/reports/fleet/csv", "", other, 200)
	var n int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE organisation_id=$1 AND resource_type IN ('user','organisation')`, org).Scan(&n); err != nil || n < 5 {
		t.Fatalf("audit count %d %v", n, err)
	}
	req("DELETE", "/organisations/"+org, "", admin, 204)
	req("GET", "/users", "", manager, 401)
}
