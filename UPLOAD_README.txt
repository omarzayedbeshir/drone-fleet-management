Ali Sprint 3 CI correction — upload these files to the same paths on branch Ali-Sprint3-Maintenance-Alerts.

Files:
- backend/internal/httpapi/auth.go
- backend/internal/httpapi/router.go
- backend/openapi.yaml

Changes:
- Adds Maintenance *maintenance.Store to AuthConfig.
- Registers maintenance routes using config.Maintenance rather than incorrectly passing the telemetry pgx pool.
- Documents GET /api/v1/missions/alternatives based on the existing handler and response type.

Do not upload or replace migrations with this ZIP. It does not change teammate-owned migration files or telemetry/grounding logic.

After upload, run GitHub Actions and inspect all checks. This patch has not been run against the live repository branch.
