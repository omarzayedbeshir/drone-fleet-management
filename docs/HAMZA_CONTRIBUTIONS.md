# Hamza — Sprint 2 + Sprint 3 handoff

Base: the supplied `drone-fleet-management-main (1).zip` (team snapshot, not a live GitHub checkout). Implemented together; no teammates' mission, AI, audit, connector or telemetry business logic was replaced. Existing frontend components were changed to use English resources, so coordinate those edits with Seif's RTL work.

## Requirements and implementation

| Assignment | Requirement | Status in this handoff |
|---|---|---|
| Organisation administration | FR-18, UC-02/02a/02b | Code added: admin list, create with initial manager invite, delete, transactional audit. Database integration unverified. |
| User administration | FR-23, UC-31a/b/c | Code added: tenant list, invitation, role changes, deactivation, existing session-revocation trigger, audit. SMTP optional; manual link fallback. Database integration unverified. |
| Dashboard permissions | FR-01, NFR-04 | Code added: admin navigation, manager administration and reports, pilot/technician restrictions, existing server-side middleware. React tests not run. |
| Resource extraction | SOC-02 | English catalogue and `t()` helper; 418 entries, including interpolation and accessible labels. Arabic/RTL is Seif's task. Backend-provided errors, dynamic data, technical identifiers and third-party map attribution remain as received. Runtime React regression and localization review pending. |
| CSV/PDF exports | FR-16, UC-20, NFR-08 | Fleet and mission reports plus maintenance-condition export; tenant scope, download UI, CSV formula protection, PDF pagination. Standalone formatter checks passed. Actual maintenance service history requires teammate's absent module; reader contract is ready but unconnected. |
| System load | NFR-01/02 | Opt-in real HTTP/TimescaleDB test (10 tenants, 1,000 simulated drones, 20 dashboard readers, 10 rounds at one message/drone/sec); not executed in this environment. |
| Outage and recovery | NFR-03, UC-25/26 | Integration test added using mock HTTP vendor, real ingestion and storage, stale status and recovery; downstream writer failure injected, not a physical DB stop. Not executed here. |

## File map

- `backend/internal/administration/`: transaction-scoped admin store and optional TLS SMTP invitation mailer.
- `backend/migrations/000016_account_invitations.sql`: one-time token hashes with expiry; no prior migration modified.
- `backend/internal/httpapi/administration.go`, `reports.go`: authenticated routes with existing origin and role guards.
- `backend/internal/reports/`: tenant queries, maintenance reader interface, CSV/PDF writers and formatter tests.
- `backend/internal/httpapi/administration_integration_test.go`, `hamza_system_integration_test.go`: admin/report isolation, load and outage tests.
- `frontend/src/Administration.tsx`, `Reports.tsx`, `Administration.test.tsx`: UI and test coverage.
- `frontend/src/locales/en.ts`, `index.ts`: resource catalogue and interpolation helper.
- Existing API configuration, router, OpenAPI, frontend app/API/style and interface components updated for wiring and localization.

## Admin demo

1. Apply migration 000016 with the normal migration runner. Sign in as an existing system administrator (see `backend/AUTH.md` for initial bootstrap).
2. Open **Organisation administration**, create an organisation with first manager name and email. A private invitation is returned once. If SMTP is configured, the API attempts to email it; otherwise deliver it manually to the intended recipient.
3. Open the link in a signed-out or private browser, choose a password, then sign in with the new account. Invitations expire after 48 hours, cannot be reused, and are invalidated on deactivation. Expired links require an operator recovery/reissue workflow; this patch does not implement reissue.
4. Open **User administration** and invite a pilot or technician. Change a role and deactivate an account. A manager cannot change their own access, create a system administrator, or make cross-tenant changes. Pilots with ongoing/future missions cannot be deactivated or reassigned to a different role until their bookings are resolved.
5. In **Reports**, choose CSV or PDF for fleet, mission, or maintenance condition. The completed maintenance-history option deliberately reports HTTP 501 until the maintenance reader is wired.
6. Review organisation/user changes in **Audit history**. The shared audit mechanism records snapshots without password/token data. Organisation deletion follows the existing cascade retention exception, so its tenant audit entries are also purged. Take a backup before testing deletion.

### Optional SMTP

Set the variables shown in `backend/.env.example`: `INVITATION_SMTP_ADDRESS` (implicit TLS, typically port 465), `INVITATION_SMTP_USERNAME`, `INVITATION_SMTP_PASSWORD`, `INVITATION_SMTP_FROM`. `APP_ORIGIN` must be the reachable public frontend origin for recipients. Never commit credentials. The server returns `email_sent` only after successful SMTP exchange. SMTP was not verified against a real mail server; otherwise the UI provides the link for private manual delivery.

### Maintenance-team handoff

When the actual completed service-history repository is merged, implement `reports.MaintenanceReader.Report(ctx, organisationID, limit) (reports.Table, error)` over that repository, scoped strictly by organisation. Wire it into `reports.Store{Maintenance: ...}` in `backend/cmd/api/main.go`. Include drone/service ID, service timestamp, service work/parts/cost where supported; validate actual fields against the merged schema. Then test both formats and cross-tenant isolation. No fabricated service records or guessed schema were introduced here.

### Report constraints

Exports are capped at 5,000 rows and fail explicitly rather than silently truncate. CSV preserves Unicode and neutralizes potential spreadsheet formulas. PDF uses built-in Courier and writes non-ASCII code points explicitly; fully rendered Arabic/Unicode PDF typography remains an improvement. Operational reports are fleet-manager-only and tenant-scoped. The maintenance condition data are current telemetry counters and fault flags, not completed service records. Audit CSV remains the existing teammate feature.

## Before submitting

Review [SYSTEM_TEST_RESULTS.md](SYSTEM_TEST_RESULTS.md), run all tests in a disposable TimescaleDB environment, record actual measurements, merge the missing maintenance module, verify SMTP if used, and coordinate resource extraction with Seif. This is an implementation handoff, not a claim that the final milestone has passed all acceptance checks.
