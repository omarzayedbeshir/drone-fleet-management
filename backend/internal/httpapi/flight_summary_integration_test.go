package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/aipolicy"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/flightsummary"
)

func TestFlightSummaryIntegration(t *testing.T) {
	ctx := context.Background()
	pool := newIntegrationPool(t)
	makeDrone := func(name string) (org, drone string) {
		t.Helper()
		err := pool.QueryRow(ctx, `WITH org AS (
			INSERT INTO organisations(name) VALUES($1) RETURNING id
		)
		INSERT INTO drones(organisation_id,name,vendor,model,serial_number)
		SELECT id,$1,'dji','Test model',$1 FROM org RETURNING organisation_id::text,id::text`, name).Scan(&org, &drone)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	org, drone := makeDrone("Local aircraft")
	otherOrg, otherDrone := makeDrone("Foreign aircraft")
	// Keep fixture chunks inside the configured telemetry retention window.
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -2)
	for _, sample := range []struct {
		org, drone, id string
		timestamp      time.Time
		status         string
	}{
		{org, drone, "prior", day.Add(-time.Second), "in_mission"},
		{org, drone, "start", day, "in_mission"},
		{org, drone, "later", day.Add(9 * time.Hour), "available"},
		{org, drone, "next", day.AddDate(0, 0, 1), "in_mission"},
		{otherOrg, otherDrone, "foreign", day.Add(9 * time.Hour), "in_mission"},
	} {
		_, err := pool.Exec(ctx, `WITH receipt AS (
			INSERT INTO telemetry_receipts(organisation_id,drone_id,source,event_id,observed_at,payload_hash)
			VALUES ($1,$2,'dji',$3,$4,decode(repeat('00',32),'hex'))
			RETURNING organisation_id,drone_id,source,event_id,observed_at
		)
		INSERT INTO telemetry_samples(organisation_id,drone_id,source,event_id,observed_at,status,flight_time_seconds,battery_cycles)
		SELECT organisation_id,drone_id,source,event_id,observed_at,$5,120,0 FROM receipt`,
			sample.org, sample.drone, sample.id, sample.timestamp, sample.status)
		if err != nil {
			t.Fatal(err)
		}
	}
	policy := aipolicy.Store{Pool: pool}
	service := &flightsummary.Service{Reader: flightsummary.PostgresReader{Pool: pool}, AIEnabled: policy.Enabled}
	token, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	request := func(role auth.Role, body string, want int) flightsummary.Report {
		t.Helper()
		mux := http.NewServeMux()
		registerFlightSummary(mux, &authHandler{config: AuthConfig{
			Origin: "http://localhost:5173", Store: testStore{user: auth.User{Role: role, OrganisationID: &org}},
		}}, service)
		r := httptest.NewRequest(http.MethodPost, "/api/v1/flight-summary", strings.NewReader(body))
		r.Header.Set("Origin", "http://localhost:5173")
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("status=%d want=%d: %s", w.Code, want, w.Body)
		}
		var report flightsummary.Report
		if want == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
		}
		return report
	}
	dayInput := `{"day":"` + day.Format(time.DateOnly) + `"}`
	request(auth.Pilot, dayInput, 403)
	request(auth.FleetManager, `{"day":"`+day.Format(time.DateOnly)+`","organisation_id":"`+otherOrg+`"}`, 400)
	facts := request(auth.FleetManager, dayInput, 200)
	if facts.Status != "facts_only" || facts.Facts.Observations != 2 || facts.Facts.InMission != 1 ||
		facts.Facts.Aircraft != 1 || facts.Facts.AircraftInMission != 1 ||
		len(facts.Sources) != 1 || facts.Sources[0].DroneID != drone {
		t.Fatalf("incorrect tenant-scoped flight summary: %+v", facts)
	}
	noData := request(auth.FleetManager, `{"day":"`+day.AddDate(0, 0, 2).Format(time.DateOnly)+`","use_ai":true}`, 200)
	if noData.Status != "no_data" || noData.Sources == nil || len(noData.Sources) != 0 {
		t.Fatalf("unexpected empty report: %+v", noData)
	}
	fallback := request(auth.FleetManager, `{"day":"`+day.Format(time.DateOnly)+`","use_ai":true}`, 200)
	if fallback.Status != "ai_not_configured" || fallback.Facts != facts.Facts || fallback.Narrative != facts.Narrative {
		t.Fatalf("expected fallback to computed facts: %+v", fallback)
	}
	if _, err := pool.Exec(ctx, `UPDATE organisations SET ai_enabled=false WHERE id=$1`, org); err != nil {
		t.Fatal(err)
	}
	service.Writer = summaryNarrator(func(context.Context, flightsummary.Facts) (string, error) {
		t.Error("opted out summary reached provider")
		return "unexpected", nil
	})
	optedOut := request(auth.FleetManager, `{"day":"`+day.Format(time.DateOnly)+`","use_ai":true}`, 200)
	if optedOut.Status != "facts_only" {
		t.Fatalf("expected facts only: %+v", optedOut)
	}

}
