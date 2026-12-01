# Final Sprint 2–3 integration handoff

Base: GitHub archive `29a93c35166437cca4f9f7ff5d89cb1f697364d4` (latest team ZIP supplied for this review). This patch is a code integration candidate, not final acceptance certification.

## Changes by assignment

- Hamza: real tenant-scoped maintenance service, alert and battery retirement CSV/PDF exports; JSON preview for browser printing; export isolation regression assertions; English/Arabic resource updates for the latest merged screens.
- Ziyad: completed service records accept optional integer cost in minor currency units, paired with a three-uppercase-letter currency code (for example 1500 EGP means 15 EGP). Both omitted/null means unknown, not zero. API and database enforce the pair/range. The existing summary remains the place to record work and parts. No historical cost values were invented. Service history and battery retirement detail are restricted to managers and technicians; pilots retain condition and issue-reporting access.
- Ali: retirement creation and paged history now appear in Maintenance for managers/technicians; the existing server snapshots lifetime cycles and preserves records. Alert and retirement exports are connected. Retirement does not reset drone counters or implement individual battery tracking.
- Omar: audited tenant AI preference, with server-side checks for Fleet Q&A and AI narration of manual and scheduled summaries. Existing tenants default to enabled to preserve behavior. Disable it on the Fleet Q&A screen; factual summaries remain available, and the existing daily summary scheduling switch remains independent. A request already sent to the external provider cannot be recalled. A preference read failure fails closed. New tests check provider suppression and tenant isolation. Existing future-only grounded-mission cancellation is deliberately retained: the software must not silently rewrite already-running flight history or pretend to command physical aircraft; the team must confirm the operating procedure for active flights.
- Seif: both catalogues include the newly merged maintenance and mission UI copy, and OpenAPI describes the new contracts. API error and stored operational message translation is not comprehensive; final Arabic/RTL browser acceptance is still required.

## Migration decision

The uploaded main branch contains `000016_account_invitations.sql` and `000016_maintenance.sql`. Its migration ledger keys and checksums by the **full filename**, not the numeric prefix. Renaming already-applied files could rerun the invitations migration. Both are retained, unmodified. New forward-only migrations are `000021_maintenance_service_cost.sql` and `000022_organisation_ai_preference.sql`. Reconcile the ledger with Seif before release if another database applied a competing branch migration. Do not delete ledger rows or blindly rename existing migrations.

## Arabic PDFs

The original direct server PDF format remains ASCII with explicit Unicode escapes. Reports now also offer **Print / Save as PDF** using a browser-generated document with actual Unicode text, RTL direction and the local font stack. Select the browser's Save as PDF destination. The JSON response is authenticated, tenant-scoped, limited to 5,000 records and rendered as text nodes (never as report-supplied markup). This is a workaround, not a claim that the direct PDF renderer supports Arabic shaping. Real browser PDF rendering needs manual verification.

## Current verification

| Check | Result |
|---|---|
| Go standalone CSV and PDF format tests | PASS (Go 1.23.2, module-independent) |
| Go standalone fleet Q&A opt-out and failure tests | PASS (Go 1.23.2, module-independent) |
| TS/TSX syntax | PASS (38 files, global TypeScript parser; not a full typecheck) |
| English/Arabic keys, placeholders and whitespace | PASS (522 matching entries each; no missing literal resource keys) |
| Locale module TypeScript typecheck | PASS |
| OpenAPI YAML and source route alignment | PASS (49 operations); full validator unavailable |
| Full Go build, vet, race and integration suites | BLOCKED (requires Go 1.26; available Go 1.23.2) |
| Frontend build and Vitest suite | BLOCKED (offline npm cache missing yallist; Node 22.16 below locked requirements) |
| Full OpenAPI validator | BLOCKED (openapi_spec_validator missing) |
| TimescaleDB, performance, recovery and coverage | NOT RUN (no Docker/database) |
| Arabic PDF browser check and usability / SUS | NOT RUN (requires browser and participants) |

Earlier evidence in other documents relates to their original snapshots, not this commit. No live LLM provider was contacted, no metrics or SUS responses were fabricated.

## Run before merging (Git Bash, root of a disposable development checkout)

See `docs/SYSTEM_TEST_RESULTS.md` for test database credentials and existing test harness limitations. Use Go 1.26+, Node 22.22.2+ (or supported compatible release), Docker Compose and a disposable TimescaleDB database. Confirm `TEST_DATABASE_URL` points only to this test database.

```bash
docker compose up -d --wait database
bash backend/scripts/migrate.sh
cd backend
export TEST_DATABASE_URL='postgres://aerosync:aerosync_local@localhost:5432/aerosync?sslmode=disable'
go build ./...
go vet ./...
go test -race ./... -count=1
bash scripts/coverage.sh
AEROSYNC_RUN_LOAD=1 go test -v ./internal/httpapi -run '^TestHamzaFullSystemLoadIntegration$' -count=1 -timeout 5m
go test -v ./internal/httpapi -run '^TestHamzaVendorOutageIntegration$' -count=1
python -m pip install -r requirements-openapi.txt
python scripts/validate_openapi.py
cd ../frontend
npm ci
npm test
npm run build
```

Test the merged UI manually as each role. Record real 1,000-drone throughput/data loss, dashboard response/visibility, vendor and downstream outage behavior, AI latency (only with approved provider or labelled mock), and measured backend coverage. Existing load harness uses normalized HTTP ingestion rather than 1,000 independent vendor adapters and does not measure browser-render timing; these gaps must be reported or measured separately. Seif must run the usability assessment with real participants and complete final release sign-off. Omar, Ali and Ziyad should review their merged behavior and agreed active-flight policy. Fix failures before merging; a local feature-branch commit is not proof of acceptance.
