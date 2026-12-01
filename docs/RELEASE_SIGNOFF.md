# Release Sign-off

Owner: Seif Eldine
Date: 1 December 2026
Commit checked: `d4725be` (main after PR #29, final integration)

## Result

| Check | Command | Result |
|---|---|---|
| Backend build and vet | `go build ./...`, `go vet ./...` | PASS |
| Backend tests with race detector and database | `go test -race -count=1 ./...` with `TEST_DATABASE_URL` on a fresh TimescaleDB with all migrations applied | PASS, all 25 packages with tests |
| Migrations on an empty database | `DATABASE_URL=... bash backend/scripts/migrate.sh` | PASS, all 22 files (000001 to 000022) applied in order |
| Backend coverage | `bash backend/scripts/coverage.sh` | PASS, 75.3% (minimum 70%) |
| Full OpenAPI validation | `python backend/scripts/validate_openapi.py` | PASS, 36 paths, 49 operations, 38 schema-checked examples, routes, DTOs and telemetry schema aligned |
| Frontend tests | `npm test` | PASS, 16 files, 67 tests |
| Frontend coverage | Vitest v8 | PASS, 71.69% statements (minimum 70%), 69.5% branches, 66.5% functions, 79.71% lines |
| Frontend build | `npm run build` | PASS |
| English and Arabic catalogues | `locales.test.ts` | PASS, 522 matching keys, placeholders and spacing kept |
| Arabic/RTL browser acceptance | Headless Chrome against the real API, signed in as fleet manager, pilot and technician | PASS, 19 screens right-to-left, 0 WCAG 2.1 AA violations (axe-core) |

## OpenAPI sign-off

`backend/openapi.yaml` passes the full validator, and every route registered in the router has a matching operation. Signed off for this release.

## Migration sequence

Both `000016_account_invitations.sql` and `000016_maintenance.sql` are kept unchanged. The migration ledger stores the full file name and its SHA-256 checksum, so the shared numeric prefix does not cause either file to be skipped or run twice. A fresh database applied all 22 files in one transaction. Existing databases must not rename or edit applied files; new changes go in new forward-only migrations.

## Backend coverage by package

| Package | Statements | Covered |
|---|---|---|
| `cmd/api` | 80 | 0.0% |
| `cmd/ardupilot-adapter` | 88 | 0.0% |
| `cmd/create-user` | 84 | 0.0% |
| `cmd/gensample` | 31 | 0.0% |
| `cmd/mockfeed` | 25 | 0.0% |
| `cmd/seal-credential` | 34 | 82.4% |
| `cmd/vendor-adapter` | 94 | 0.0% |
| `internal/adapters` | 2 | 100.0% |
| `internal/adapters/adaptertest` | 58 | 72.4% |
| `internal/adapters/ardupilot` | 336 | 88.7% |
| `internal/adapters/csvreplay` | 140 | 97.9% |
| `internal/adapters/dji` | 164 | 86.6% |
| `internal/adapters/djisource` | 23 | 95.7% |
| `internal/adapters/external` | 157 | 86.6% |
| `internal/administration` | 231 | 57.1% |
| `internal/aipolicy` | 17 | 70.6% |
| `internal/anthropic` | 40 | 67.5% |
| `internal/audit` | 47 | 93.6% |
| `internal/auth` | 55 | 83.6% |
| `internal/buffer` | 47 | 85.1% |
| `internal/catalog` | 13 | 84.6% |
| `internal/connectors` | 375 | 79.5% |
| `internal/credentials` | 104 | 95.2% |
| `internal/database` | 28 | 39.3% |
| `internal/drones` | 141 | 90.8% |
| `internal/fleet` | 47 | 97.9% |
| `internal/fleetqa` | 81 | 81.5% |
| `internal/flightsummary` | 121 | 75.2% |
| `internal/httpapi` | 1066 | 72.6% |
| `internal/ingestion` | 140 | 95.7% |
| `internal/maintenance` | 112 | 80.4% |
| `internal/missions` | 171 | 81.3% |
| `internal/mockfeed` | 226 | 95.6% |
| `internal/normalize` | 125 | 96.8% |
| `internal/privacy` | 25 | 100.0% |
| `internal/rawutil` | 41 | 85.4% |
| `internal/reports` | 117 | 85.5% |
| `internal/telemetry` | 321 | 86.3% |

The `cmd/*` programs are thin `main` functions that read configuration and start a server or tool, so they are not run by unit tests. Their logic lives in the `internal` packages above. The lowest internal packages are `database` (39.3%, connection setup) and `administration` (57.1%).

## Known gaps

| Gap | Impact | Plan |
|---|---|---|
| Usability sessions with real participants not run | SUS score not measured | Planned for the next release, see `docs/USABILITY_ASSESSMENT.md` section 6 |
| Stored audit values (`created`, `drone`) shown in English in the Arabic interface | Cosmetic | Map stored values to catalogue labels |
| Direct server PDF cannot shape Arabic | Arabic names unreadable in that format | Use the browser Print / Save as PDF option added in the final integration |
| 1,000-drone load test not re-run for this sign-off | Throughput figures come from the integration notes | Run `TestHamzaFullSystemLoadIntegration` with `AEROSYNC_RUN_LOAD=1` before production |
