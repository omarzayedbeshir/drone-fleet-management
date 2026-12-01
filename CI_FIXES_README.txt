Ali Sprint 3 CI corrections

Upload these files to the matching paths on Ali-Sprint3-Maintenance-Alerts.

Included:
- backend/internal/maintenance/store.go and store_test.go: package required by maintenance.go.
- frontend/src/App.tsx: passes the authenticated user into Maintenance, fixing the TS2741 build error.
- backend/openapi.yaml: documents the seven maintenance routes reported as missing by validate_openapi.py.

Do not replace migrations 16-18 with this ZIP; it contains CI fixes only.
After upload, inspect the diff and rerun CI. These changes have not been validated against the remote GitHub runner.
