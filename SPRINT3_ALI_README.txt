ALI — SPRINT 3 FILES

Assigned work:
1. Critical-alert acknowledgement and escalation.
2. Battery retirement records.

Files changed:
- backend/migrations/000016_maintenance_alerts_battery_retirements.sql
- backend/internal/httpapi/maintenance.go
- backend/internal/httpapi/router.go
- backend/cmd/api/main.go
- backend/API.md
- frontend/src/Maintenance.tsx
- frontend/src/App.tsx

Database:
Apply migration 000016 after migrations 000001–000015 using the project's existing migration process.

Alert producer handoff:
POST /api/v1/maintenance/alerts with drone_id, title, description, severity.
Severity values: warning, critical, emergency.
Notifications being marked read remain separate from alert acknowledgement.
Critical/emergency alerts escalate at 15 and 30 minutes while still open.

Battery retirement:
POST /api/v1/drones/{drone_id}/battery-retirements with battery_serial and reason.
The server records the current drone-level battery cycle total and configured rated cycles.

Important integration boundary:
This Hamza-Sprint2-3 snapshot contains battery-cycle baseline/rating support but no existing maintenance-alert producer/notification module. The new alert endpoint and PostgreSQL notification channels provide a handoff for that module. Confirm the teammate's notification service subscribes to maintenance_alert_created and maintenance_alert_escalated before claiming end-to-end notification delivery.

Verification:
The available environment has Go 1.23.2 while the repository requires Go 1.26.0, and cannot download the required toolchain. Frontend dependencies are not installed. Therefore full Go/React tests and database integration tests have not been run here. Run CI after upload.
