# Hamza — system test evidence

> This records the original Hamza implementation snapshot. For the latest combined team changes and verification status, see [FINAL_INTEGRATION.md](FINAL_INTEGRATION.md).

## Executed in the artifact-generation environment

| Check | Result | Evidence |
|---|---|---|
| Go CSV formatter (Unicode, quoting, formula protection) | PASS | Standalone `TestCSVProtectionAndUnicode` under Go 1.23.2, independent of project dependencies. |
| Go PDF formatter (pagination, escaping) | PASS | Standalone `TestPDFPagesAndEscaping` under Go 1.23.2. |
| Sample PDF parse | PASS | Poppler `pdfinfo` accepted generated A4 PDF 1.4; `pdftotext` recovered title, headers and both example rows. |
| TypeScript/TSX syntax and static resource keys | PASS | TypeScript parser inspected 32 files; 418 resource entries; zero parse or missing literal key errors. This is not a full typecheck. |
| Go source formatting / syntax | PASS | `gofmt` completed on new and modified Go sources. This is not a compile. |
| OpenAPI YAML / route alignment | PASS | PyYAML parsed spec; all 34 documented method/path pairs exactly matched registered routes. |
| Complete Go tests / build | BLOCKED | Repository requires Go 1.26.0; available version 1.23.2. Toolchain download failed (network/DNS denied). |
| Complete frontend tests / build | BLOCKED | `npm ci --offline` failed on uncached `yallist@3.1.1`; Node 22.16.0 is also below some locked dependency engine requirements. |
| Full OpenAPI validator | BLOCKED | Python dependency `openapi_spec_validator` absent. |
| TimescaleDB integration tests | NOT RUN | No Docker executable or disposable TimescaleDB service available. |
| Full system load/outage tests | NOT RUN | Same database/toolchain blocker. No measured throughput, loss, response times or uptime are claimed. |

## Reproduce locally (Git Bash, from repository root)

Use a supported Node release (e.g. Node 22.22.2+ within 22.x), Go 1.26+, Docker Compose, and an isolated development/test database. Existing user data and credentials are not needed. The test helper creates its own schema, applies migrations and drops the schema after each test. The load test writes 10,000 observations, so run only on a disposable database and do not point it at production.

```bash
docker compose up -d --wait database
bash backend/scripts/migrate.sh
cd backend
# Change this URL if your test Compose credentials or port differ.
export TEST_DATABASE_URL='postgres://aerosync:aerosync_local@localhost:5432/aerosync?sslmode=disable'
go test -race ./... -count=1
go vet ./...
go build ./...
go test -v ./internal/httpapi -run '^TestHamzaAdministrationAndReportsIntegration$' -count=1
go test -v ./internal/httpapi -run '^TestHamzaVendorOutageIntegration$' -count=1
AEROSYNC_RUN_LOAD=1 go test -v ./internal/httpapi -run '^TestHamzaFullSystemLoadIntegration$' -count=1 -timeout 5m
python -m pip install -r requirements-openapi.txt
python scripts/validate_openapi.py
cd ../frontend
npm ci
npm test
npm run build
```

PowerShell alternative for the opt-in environment flags (from `backend`):

```powershell
$env:TEST_DATABASE_URL = 'postgres://aerosync:aerosync_local@localhost:5432/aerosync?sslmode=disable'
$env:AEROSYNC_RUN_LOAD = '1'
go test -v ./internal/httpapi -run '^TestHamzaFullSystemLoadIntegration$' -count=1 -timeout 5m
Remove-Item Env:AEROSYNC_RUN_LOAD
```

## Acceptance test results — to be populated from actual output

The load test logs counts, elapsed time, effective throughput, request p95, errors, and final-round visibility delay. It uses the real API + database and normalized telemetry POSTs (not 1,000 independent vendor adapters). The dashboard API is a proxy for browser render time, and the test samples visibility after final-round writes. It does not measure live LLM responses, 99% monthly uptime, sustained production traffic or a browser rendering benchmark.

| Metric | Target | Actual |
|---|---|---|
| Simulated workload | 10 orgs × 100 drones, 1 msg/s per drone, 20 concurrent readers | Not measured |
| Offered telemetry | 10,000 over 10 one-second rounds | Not measured |
| Persisted telemetry and missing observations | No missing samples for offered test workload | Not measured |
| Dashboard API p95 | ≤ 3 s (API proxy only) | Not measured |
| Final-round telemetry visibility | ≤ 10 s | Not measured |
| LLM latency | ≤ 15 s p95, separately when approved test provider configured | Not measured |
| Vendor outage, stale status/last update, recovery | Pass each condition | Not run |
| Downstream write retry and recovery | Pass each condition | Not run |

For full milestone sign-off, also test the merged maintenance/alert flows, full browser dashboard timing, real database interruption/restoration and recovery, longer sustained adapter-driven load, and AI timings with an approved provider or clearly labelled mock. Collect CI logs and screenshots; never report unexecuted tests as passed.
