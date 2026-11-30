# Maintenance and scheduling integration

Implemented in migration `000016_maintenance.sql`, the maintenance API/UI, and the mission alternatives API/UI. Apply migrations before starting the updated API. Existing missions and telemetry routes are preserved.

## Contracts to agree with teammates

| Owner | What to agree before integration | Current implementation / assumption |
| --- | --- | --- |
| Omar — missions | Aircraft compatibility, freshness, and what to do with already scheduled missions when an aircraft becomes grounded | Alternatives require the same vendor and model, available telemetry no older than 30 seconds, no open maintenance alert, and no overlapping drone booking. Pilot availability is checked separately. Suggestions reserve nothing; Save remains authoritative. Grounding blocks new assignments and edits but does not cancel existing missions. Mission payload, permissions, rationale and booking constraints are unchanged. |
| Ali — alerts and batteries | Fault severity mapping, acknowledgement/escalation, and battery replacement/retirement | Every telemetry fault and critical pilot report grounds the aircraft. Flight-hour and rated-cycle thresholds are warnings. Inbox read status is not critical-alert acknowledgement. Add acknowledgement/escalation against stable alert IDs; do not replace the existing deduplication. Unknown cycle provenance does not trigger a cycle warning; known simulated/manual/telemetry counts do. Retirement and per-battery identity remain Ali's scope. |
| Seif — security, audit, integration | System actor convention, translations and OpenAPI sign-off | Human mutations use the shared transactional audit recorder. SQL-generated alert/grounding audit events use UUID `00000000-0000-0000-0000-000000000000` with `actor_type: system` in the after snapshot. Agree this convention and its audit-screen label. New UI text is English and needs the shared Arabic/RTL resource integration. New routes and schemas are in `backend/openapi.yaml`. |
| Hamza — administration, reports and system testing | Recipient/role rules, report exports, and ingestion-load impact | Active managers and technicians receive all new alerts; active tenant pilots additionally receive critical alerts. These are persisted in-app notifications, loaded on opening/refreshing the screen; no email/SMS/push transport is assumed. Managers/technicians configure service thresholds and record service; pilots can report issues. All queries are tenant-scoped, inbox reads recipient-scoped. Include new history tables in exports and measure synchronous alert/audit work under ingestion load. |

Talk to Omar and Ali first, then review the shared contract with Seif and include Hamza in the combined acceptance test. These are assumptions requiring agreement, not claims that the other members have implemented their parts.

## Rules and extension points

- `GET /api/v1/drones/{id}/maintenance` exposes grounding, counters, alerts, reports and service history. `drones.status = grounded` remains the scheduler's canonical gate.
- `PUT .../maintenance/threshold` sets an absolute lifetime flight-time service point in seconds; null disables it. Recording service does not reset lifetime counters or automatically move this threshold.
- Battery alerts use the existing rated cycles and alert fraction configuration. No manufacturer rating is invented.
- `POST .../maintenance/issues` accepts warning or critical reports. `POST .../maintenance/services` records work, optionally resolves selected reports, and optionally releases grounding. Records are immutable; resolutions and changes are audited.
- Critical conditions must be cleared before service can release grounding. Clearing telemetry faults alone does not release the safety latch. Release sets status to unknown; fresh telemetry establishes availability. Existing scheduling permits non-grounded unknown aircraft, while alternatives conservatively require fresh available telemetry; Omar should confirm that distinction.
- Alerts deduplicate by tenant, aircraft and condition while open. Recurrence after resolution creates a new alert and one notification per eligible recipient. Marking an inbox item read never resolves or acknowledges its alert.
- Threshold/fault evaluation and notification inserts occur in the caller's database transaction. Audit or notification persistence failure rolls back the triggering mutation. Ali's escalation worker should use this durable state and an agreed retry/deduplication contract for any external delivery.
- Service/report history and notifications return pages of 100 using `offset`. The overview offset applies separately to each history array. New reports/services are not idempotent requests; callers must not automatically replay a timed-out POST without checking history.
- `GET /api/v1/missions/alternatives` accepts drone_id, pilot_id, starts_at, ends_at and optional mission_id. It returns up to 20 candidates and pilot_available; edited mission bookings are excluded. Booking windows are half-open, so adjacent missions do not conflict.

## Combined acceptance scenario

1. Apply all migrations on a disposable TimescaleDB database and create manager, pilot and technician accounts in two tenants.
2. Cross a flight-hour/rated-cycle threshold twice: expect one open alert and one inbox item per eligible user, with no cross-tenant visibility.
3. Report a critical issue as the pilot: confirm grounding, visible status, and a 409 scheduling response. A different drone must not hide a conflicting pilot booking.
4. Request an alternative, save it, then verify overlapping bookings are rejected, adjacent bookings are allowed, editing excludes its own booking, and cancellation releases the booking.
5. Attempt release with an unresolved critical condition (409). Record inspected service resolving that report and releasing grounding; confirm immutable history and audit entries. Repeat with live fault flags.
6. Inject audit-storage failure: confirm the report, grounding and notifications all roll back together.
7. Run existing tenant/role, telemetry, mission and frontend suites. Ali/Hamza should also run the 1,000-drone ingestion workload because alert fanout adds database writes.

Automated coverage is in `backend/internal/httpapi/maintenance_integration_test.go`, `backend/internal/maintenance/store_test.go`, `frontend/src/Maintenance.test.tsx` and `frontend/src/Missions.test.tsx`, alongside existing mission integration tests. Real database tests require `TEST_DATABASE_URL`; without it they skip. Full ArduPilot SITL tests require their separate endpoint.

## Verification performed on 2026-11-28

- Frontend: all 40 tests passed with `npm test -- --maxWorkers=1`; production build passed. Serial execution avoided two timeouts seen during concurrent VM setup.
- OpenAPI validator: 25 paths, 33 operations and 38 checked examples passed. `go vet ./...` and whitespace checks passed.
- Browser: maintenance screen reviewed at 1280px and 390px using API fixtures; no page errors or horizontal mobile overflow. This is a rendering check, separate from the real database integration tests.
- Disposable TimescaleDB 2.26.0 / PostgreSQL 17: the maintenance/scheduling test passed, including roles, tenant isolation, deduplication, busy pilots, booked/stale/grounded/warning candidates, adjacent bookings, edits, cancellations, service release and audit rollback.
- The complete race-enabled backend run exposed an old telemetry assertion expecting in_mission despite fault flags. The assertion now checks grounded, preserves the historical reported status, and verifies late telemetry cannot reopen an obsolete fault alert.
- A real SITL endpoint, external notification delivery, the 1,000-drone load target and end-to-end Arabic/RTL integration were not exercised by this task.
- Final result: the corrected telemetry integration test passed with the race detector. All other tests passed in the preceding full backend/API runs; the full suite was not repeated after this test-only correction. The failed-deletion check now compares the audit count before and after rather than assuming no earlier maintenance audit events.
