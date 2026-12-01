package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/adapters/dji"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/credentials"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/drones"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/ingestion"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/mockfeed"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/telemetry"
)

// This is opt-in: 10 tenants x 100 drones, 20 concurrent dashboard clients,
// a paced normalized HTTP telemetry workload, and real database persistence.
// It does not exercise 1,000 independent real vendor adapters or browser rendering.
func TestHamzaFullSystemLoadIntegration(t *testing.T) {
	if os.Getenv("AEROSYNC_RUN_LOAD") != "1" {
		t.Skip("set AEROSYNC_RUN_LOAD=1 for the sustained workload")
	}
	pool := newIntegrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	authStore := &auth.PostgresStore{Pool: pool}
	ts := &telemetry.PostgresStore{Pool: pool}
	h, err := NewAuthenticatedHandler(AuthConfig{Store: authStore, Registry: &drones.PostgresStore{Pool: pool, Recorder: audit.PostgresRecorder{}}, Telemetry: ts, Origin: "http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h)
	defer server.Close()
	client := &http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{MaxIdleConns: 150, MaxIdleConnsPerHost: 150, MaxConnsPerHost: 150}}
	defer client.CloseIdleConnections()
	type device struct{ id, token string }
	devs := []device{}
	readers := []string{}
	newSession := func(org string) string {
		t.Helper()
		token, _ := auth.NewToken()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO users(organisation_id,name,email,password_hash,role) VALUES($1,'Load manager',$2,'fixture-hash','fleet_manager') RETURNING id::text`, org, strings.ToLower(token)+"@example.test").Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := authStore.CreateSession(ctx, auth.Credentials{User: auth.User{ID: id}, PasswordHash: "fixture-hash"}, token); err != nil {
			t.Fatal(err)
		}
		return token
	}
	for i := 0; i < 10; i++ {
		var org string
		if err = pool.QueryRow(ctx, `INSERT INTO organisations(name) VALUES($1) RETURNING id::text`, fmt.Sprintf("Load tenant %d", i)).Scan(&org); err != nil {
			t.Fatal(err)
		}
		ingest := newSession(org)
		readers = append(readers, newSession(org), newSession(org))
		rows, err := pool.Query(ctx, `INSERT INTO drones(organisation_id,name,vendor,model,serial_number) SELECT $1,'Load drone '||n,'dji','Simulated','LOAD-'||n FROM generate_series(1,100) n RETURNING id::text`, org)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			devs = append(devs, device{id, ingest})
		}
		if err = rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
	request := func(method, path, token string, body []byte) (int, []byte, error) {
		r, e := http.NewRequestWithContext(ctx, method, server.URL+"/api/v1"+path, bytes.NewReader(body))
		if e != nil {
			return 0, nil, e
		}
		r.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		r.Header.Set("Origin", "http://localhost:5173")
		r.Header.Set("Content-Type", "application/json")
		res, e := client.Do(r)
		if e != nil {
			return 0, nil, e
		}
		defer res.Body.Close()
		data, e := io.ReadAll(res.Body)
		return res.StatusCode, data, e
	}
	// This workload measures steady-state ingestion. Optionally leave the chunk
	// cold to exercise concurrent first-write chunk creation and transaction retry.
	if os.Getenv("AEROSYNC_LOAD_COLD_CHUNK") != "1" {
		warmupAt := time.Now().UTC().Add(-time.Second)
		warmup, err := json.Marshal(telemetry.Sample{EventID: "warmup-before-load", Source: "csv", ObservedAt: warmupAt, Status: "available", FlightTimeSeconds: 0, BatteryCycles: 1, FaultFlags: []string{}})
		if err != nil {
			t.Fatal(err)
		}
		code, _, err := request("POST", "/drones/"+devs[0].id+"/telemetry", devs[0].token, warmup)
		if err != nil || code != http.StatusCreated {
			t.Fatalf("initialize telemetry chunk: status=%d err=%v", code, err)
		}
	}
	const seconds = 10
	var accepted, failed, readErrors atomic.Int64
	var mu sync.Mutex
	latencies := []time.Duration{}
	visibility := []time.Duration{}
	stop := make(chan struct{})
	var readersWG sync.WaitGroup
	for _, token := range readers {
		readersWG.Add(1)
		go func(token string) {
			defer readersWG.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				start := time.Now()
				code, b, e := request("GET", "/drones?limit=100", token, nil)
				if e != nil || code != 200 {
					readErrors.Add(1)
				} else {
					var p struct {
						Drones []drones.Drone `json:"drones"`
					}
					if json.Unmarshal(b, &p) != nil || len(p.Drones) != 100 {
						readErrors.Add(1)
					}
				}
				mu.Lock()
				latencies = append(latencies, time.Since(start))
				mu.Unlock()
				select {
				case <-stop:
					return
				case <-time.After(250 * time.Millisecond):
				}
			}
		}(token)
	}
	type job struct {
		d     device
		round int
		due   time.Time
	}
	jobs := make(chan job, 10000)
	var workers sync.WaitGroup
	for i := 0; i < 100; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := range jobs {
				sample := telemetry.Sample{EventID: fmt.Sprintf("load-%d", j.round), Source: "csv", ObservedAt: j.due.UTC(), Status: "available", FlightTimeSeconds: int64(j.round + 1), BatteryCycles: 1, FaultFlags: []string{}}
				raw, _ := json.Marshal(sample)
				code, _, e := request("POST", "/drones/"+j.d.id+"/telemetry", j.d.token, raw)
				if e != nil || code != 201 {
					failed.Add(1)
					continue
				}
				accepted.Add(1)
				if j.round == seconds-1 {
					code, b, e := request("GET", "/drones/"+j.d.id, j.d.token, nil)
					var p struct {
						Drone drones.Drone `json:"drone"`
					}
					if e != nil || code != 200 || json.Unmarshal(b, &p) != nil || p.Drone.LastTelemetryAt == nil || p.Drone.LastTelemetryAt.Before(j.due.Truncate(time.Microsecond)) {
						readErrors.Add(1)
					} else {
						mu.Lock()
						visibility = append(visibility, time.Since(j.due))
						mu.Unlock()
					}
				}
			}
		}()
	}
	start := time.Now()
	for round := 0; round < seconds; round++ {
		due := start.Add(time.Duration(round) * time.Second)
		if delay := time.Until(due); delay > 0 {
			time.Sleep(delay)
		}
		for _, d := range devs {
			jobs <- job{d, round, due}
		}
	}
	close(jobs)
	workers.Wait()
	elapsed := time.Since(start)
	close(stop)
	readersWG.Wait()
	var persisted int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM telemetry_samples WHERE event_id LIKE 'load-%'`).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	p95 := func(a []time.Duration) time.Duration {
		if len(a) == 0 {
			return 0
		}
		sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
		return a[(95*len(a)+99)/100-1]
	}
	maxVisibility := time.Duration(0)
	for _, v := range visibility {
		if v > maxVisibility {
			maxVisibility = v
		}
	}
	t.Logf("offered=%d accepted=%d persisted=%d failed=%d missing=%d elapsed=%s effective_rate=%.1f/s dashboard_requests=%d dashboard_p95=%s dashboard_errors=%d visibility_samples=%d visibility_max=%s", seconds*len(devs), accepted.Load(), persisted, failed.Load(), seconds*len(devs)-persisted, elapsed, float64(persisted)/elapsed.Seconds(), len(latencies), p95(latencies), readErrors.Load(), len(visibility), maxVisibility)
	acceptanceFailed := failed.Load() != 0 || persisted != seconds*len(devs) || readErrors.Load() != 0 || len(latencies) == 0 || p95(latencies) > 3*time.Second || len(visibility) != len(devs) || maxVisibility > 15*time.Second
	if failed.Load() != 0 || persisted != seconds*len(devs) {
		// The integration schema is dropped in cleanup. Print the table and
		// chunk OIDs now so PostgreSQL's deadlock relation IDs can be identified
		// from the same failing run.
		rows, mapErr := pool.Query(ctx, `SELECT c.oid::text,n.nspname,c.relname
FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
WHERE c.relkind IN ('r','p','i') AND (
 n.nspname=current_schema() OR c.oid IN (
  SELECT format('%I.%I',chunk_schema,chunk_name)::regclass
  FROM timescaledb_information.chunks
  WHERE hypertable_schema=current_schema() AND hypertable_name='telemetry_samples'
 )) ORDER BY c.oid`)
		if mapErr != nil {
			t.Logf("could not map telemetry relation OIDs: %v", mapErr)
		} else {
			for rows.Next() {
				var oid, schema, relation string
				if err := rows.Scan(&oid, &schema, &relation); err != nil {
					t.Logf("could not read telemetry relation map: %v", err)
					break
				}
				t.Logf("telemetry relation oid=%s name=%s.%s", oid, schema, relation)
			}
			rows.Close()
		}
	}
	if acceptanceFailed {
		t.Error("Load acceptance criteria failed; inspect measured results")
	}
}

func TestHamzaVendorOutageIntegration(t *testing.T) {
	pool := newIntegrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	var org, id, actor string
	if err := pool.QueryRow(ctx, `INSERT INTO organisations(name) VALUES('Outage') RETURNING id::text`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO drones(organisation_id,name,vendor,model,serial_number) VALUES($1,'Outage drone','dji','Simulated','OUT-1') RETURNING id::text`, org).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users(organisation_id,name,email,password_hash,role) VALUES($1,'Manager','outage@example.test','fixture-hash','fleet_manager') RETURNING id::text`, org).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	feed := mockfeed.New(mockfeed.Config{DroneIDs: []string{"OUT-1"}})
	server := httptest.NewServer(mockfeed.NewServer(feed, mockfeed.ServerConfig{Token: "test"}))
	defer server.Close()
	source, err := dji.New(dji.Config{BaseURL: server.URL, Credentials: credentials.StaticProvider{"dji": {"api_key": "test"}}, PollInterval: 100 * time.Millisecond, MaxConsecutiveFailures: 1})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := ingestion.New(ingestion.Config{Source: source, Serial: "OUT-1", Vendor: "dji", Simulated: true, Capacity: 8, RetryMin: 100 * time.Millisecond, RetryMax: 400 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	writer := &telemetry.PostgresStore{Pool: pool}
	registry := &drones.PostgresStore{Pool: pool, Freshness: time.Second}
	var downstream atomic.Bool
	var retries atomic.Int64
	var accepted atomic.Int64
	done := make(chan error, 1)
	go func() {
		done <- adapter.Run(ctx, func(c context.Context, s telemetry.Sample) error {
			if downstream.Load() {
				retries.Add(1)
				return errors.New("simulated downstream outage")
			}
			raw, _ := json.Marshal(s)
			_, err := writer.Ingest(c, org, actor, id, raw)
			if err == nil {
				accepted.Add(1)
			}
			return err
		})
	}()
	defer func() { cancel(); <-done }()
	wait := func(label string, condition func() bool) {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			if condition() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("Timed out: %s (health=%+v)", label, adapter.Health())
	}
	wait("initial telemetry", func() bool { return accepted.Load() > 0 })
	feed.SetFaults(mockfeed.Faults{Down: true})
	wait("stale status", func() bool {
		d, e := registry.Get(ctx, org, id)
		return e == nil && d.Status == "unknown" && d.LastTelemetryAt != nil
	})
	before := accepted.Load()
	feed.SetFaults(mockfeed.Faults{})
	wait("vendor recovered", func() bool { return accepted.Load() > before })
	downstream.Store(true)
	wait("buffered write retry", func() bool { return retries.Load() > 0 })
	before = accepted.Load()
	downstream.Store(false)
	wait("downstream recovered", func() bool { return accepted.Load() > before })
	t.Logf("Vendor outage -> stale status with timestamp -> vendor recovery -> simulated downstream write failure -> retry recovery; accepted=%d retries=%d", accepted.Load(), retries.Load())
}
