ALI SPRINT 3 - INTEGRATED UPLOAD PACKAGE

Target branch: Ali-Sprint3-Maintenance-Alerts
Source: teammate's integrated maintenance/mission snapshot

IMPORTANT: Before uploading, DELETE the existing file from your branch:
backend/migrations/000016_maintenance_alerts_battery_retirements.sql
Do not keep that competing migration 16.

Upload the files in this ZIP to the exact matching repository paths.
This package includes the reconciled migrations 16, 17, and 18, plus the
alert lifecycle / battery-retirement implementation and required wiring.
Migrations 1-15 remain unchanged. Do not add migration 19 or 20 from this package.

Included implementation:
- Uses the existing maintenance_alerts table/IDs from migration 16.
- Adds acknowledgement separate from notification read status and resolution.
- Escalates unacknowledged critical/emergency alerts at 15 and 30 minutes.
- Adds battery retirement snapshots and immutable history.
- Wires alert lifecycle routes into maintenance and starts escalation worker.

FAULT SEVERITY LIMITATION:
This package does NOT implement a telemetry fault-code-to-severity taxonomy.
The integrated SQL still classifies all drones.fault_flags entries as critical.
Do not claim the severity mapping is complete. It needs an agreed code taxonomy
and a separate reviewed change. No unapproved migration 20 is included.

MIGRATION CAUTION:
This sequence targets a branch/database that has migrations 1-15 and has NOT
applied Ali's competing original migration 16. If that old migration has already
run on a shared database, do not rename/delete migration history blindly; the
database migration ledger must be reconciled by the team first.

After uploading, inspect the GitHub diff. The expected migration folder should
contain 000001-000015 unchanged, then 000016_maintenance.sql,
000017_grounded_mission_cancellation.sql, and 000018_alert_lifecycle_notifications.sql.
Hamza's account invitation migration 19 is a separate coordinated change.

Tests: This ZIP was assembled from the integrated source snapshot; the full test
suite was not rerun during packaging. Do not merge until required CI checks pass
and the team agrees on the remaining fault-severity mapping.
