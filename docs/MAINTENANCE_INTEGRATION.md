# Maintenance and scheduling integration

## Agreed behavior as of 2026-11-30

Omar confirmed that replacement aircraft do not need the same manufacturer or model, and that grounding should cancel upcoming missions.

- Suggestions now consider any aircraft in the tenant, excluding the original drone. They still require fresh available telemetry (default 30 seconds), no unresolved maintenance alert, and no overlapping booking. The pilot must also be available. Suggestions reserve nothing; saving rechecks eligibility and conflicts.
- The system has no payload, sensor or endurance requirements in the mission schema. An available suggestion is therefore not a guarantee of mission-specific capability; the scheduler must verify suitability.
- Grounding cancels non-cancelled missions whose start time is strictly in the future at the grounding transition. Running and historical missions remain unchanged. This implements the user's request for upcoming missions; handling an aircraft already in flight remains an operational decision.
- Cancellation, grounding and audit are one transaction. Audit records identify the system actor and `reason: drone_grounded`. Repeated grounding does not duplicate cancellation events. Releasing grounding does not restore cancelled bookings.
- Migration 17 also cancels upcoming bookings for aircraft already grounded at upgrade. Mission edits acquire aircraft locks before mission locks to avoid deadlocks with grounding.

## Ali's alert lifecycle integration

Adapted from `origin/Ali-Sprint3-Maintenance-Alerts`, commit `bced3dc` (implementation `d4e3005`). The existing condition-alert IDs and report/service history are preserved.

- Alert severity supports warning, critical and emergency. Critical/emergency producer alerts ground the aircraft, just like critical pilot reports and current telemetry fault flags.
- Acknowledgement is separate from inbox read status and from resolution. Managers/technicians can acknowledge; that stops further escalation but does not release grounding.
- Unacknowledged critical/emergency alerts escalate to level 1 after 15 minutes and level 2 after 30 minutes. The API worker checks at startup and once per minute. After downtime, an alert may advance directly to the currently due level.
- Initial creation and escalation insert durable in-app notifications in the same database transaction. Each recipient gets at most one item for each alert/escalation level. A delivery failure rolls back the escalation, allowing a subsequent retry. No transient `pg_notify` listener is required for delivery.
- Active managers/technicians receive all alerts; active tenant pilots additionally receive critical/emergency alerts. Acknowledgement does not mark these notifications read. External email/SMS/push delivery is not connected.
- Manual producer alerts can be resolved through the resolution endpoint. Automatically generated telemetry/threshold/report alerts must be cleared through their source or a service record. Resolving an alert alone does not release grounding; inspected service is still required.
- Battery retirement APIs preserve serial, cycle/rating snapshot, reason, time and actor. Retirement history is immutable. Recording retirement does not reset drone lifetime counters or create a new battery identity.

### Migration conflict to communicate to Ali and Seif

Both original branches used migration number 16 and created incompatible `maintenance_alerts` tables. This integration uses:

1. `000016_maintenance.sql` for condition alerts, reports, service history and inbox.
2. `000017_grounded_mission_cancellation.sql` for automatic cancellation and upgrade backfill.
3. `000018_alert_lifecycle_notifications.sql` to reconcile Ali's lifecycle fields and battery retirements with the existing table and inbox.

**Do not also apply Ali's original `000016_maintenance_alerts_battery_retirements.sql` or replace the combined route registration with his original file.** His routes are integrated in `alert_lifecycle.go`. If another environment already applied Ali's competing migration, inspect its migration ledger and prepare a dedicated data-preserving upgrade before deployment; this sequence targets main plus the maintenance implementation in this branch.

## API contracts

Existing report/service/threshold/notification routes remain available. The added Ali-compatible routes are:

- `GET/POST /api/v1/maintenance/alerts`
- `POST /api/v1/maintenance/alerts/{id}/acknowledge`
- `POST /api/v1/maintenance/alerts/{id}/resolve` (manual producers only)
- `GET/POST /api/v1/drones/{id}/battery-retirements`

Lifecycle routes are restricted to tenant managers/technicians. Retirement reads use pages of 100 with `offset`. Alert listing returns the latest 200. The maintenance overview exposes lifecycle state; its UI provides separate acknowledge/resolve actions. Retirement APIs now have frontend creation and history controls for managers and technicians.

All new routes and response schemas are documented in `backend/openapi.yaml`. Human alert changes carry their actual actor ID in the shared audit table; automatic escalation/cancellation uses `00000000-0000-0000-0000-000000000000`. SQL-generated alert snapshots include `actor_type`.

## Remaining teammate decisions

| Person | What still needs agreement |
| --- | --- |
| Omar | Confirm how to handle grounding during an already-running mission. Suggestions no longer restrict manufacturer/model; capability checks are manual until mission requirements exist. Existing Save permits non-grounded unknown aircraft, while suggestions require fresh available telemetry. |
| Ali | Supply a fault-code-to-severity mapping: the branch supplies severity levels but no taxonomy, so telemetry flags still map to critical. Confirm notification recipients and the migration reconciliation above. Retirement records currently snapshot drone counters; per-battery identity/replacement remains separate work. |
| Seif | Review the shared system-actor convention, the combined migration sequence, OpenAPI sign-off and English UI strings for Arabic/RTL integration. |
| Hamza | Alert/service/retirement exports are connected; run synchronous alert/audit/notification writes under the 1,000-drone workload. |

Other retained rules: flight-hour service thresholds are absolute lifetime seconds; service does not reset counters or advance the threshold automatically. Unknown cycle provenance does not produce a cycle warning, while known telemetry/manual/simulated counts can. Issue/service POSTs are not idempotent and should not be automatically replayed after a timeout without checking history.

## Verification

Regression coverage includes cross-manufacturer/model suggestions; booked, stale, grounded and warning candidates; pilot conflicts; adjacent windows; edit/cancel flows; future-only cancellation and upgrade backfill; cancellation/audit rollback; concurrent mission editing and grounding; emergency notification delivery; acknowledgement versus read state; 15/30-minute escalation and deduplication; delivery rollback/retry; tenant/role boundaries; and immutable battery retirement snapshots.

The test migration helper now applies migrations transactionally, matching the production runner. This prevents Timescale retention workers from racing a partially installed test schema.

Database integration tests require `TEST_DATABASE_URL` pointing to a disposable TimescaleDB database. Frontend tests run with `npm test -- --maxWorkers=1`; build uses `npm run build`. API documentation uses `backend/scripts/validate_openapi.py`. Real ArduPilot SITL, external notification delivery, the 1,000-drone load target and Arabic/RTL acceptance are separate checks.

Verified on 2026-11-30: `go test -race ./... -count=1` passed with real TimescaleDB 2.26.0 / PostgreSQL 17 and `TEST_DATABASE_URL`; all 41 frontend tests passed; production build and `go vet ./...` passed; OpenAPI validation passed for 29 paths, 39 operations and 38 examples. SITL-only tests remained skipped without a simulator endpoint.
