# AeroSync

Mixed-vendor drone fleet management. React + TypeScript + Vite, a Go HTTP API with session authentication, and TimescaleDB.

## Prerequisites

- Node.js 22.12+ and npm
- Go 1.26+
- Docker with Compose (for the database)

## Local development

Start the database and apply migrations from the repository root:

```sh
# First setup only; keep an existing .env and database volume.
test -f .env || cp .env.example .env
docker compose up -d --wait database
./backend/scripts/migrate.sh
```

Start the API in one terminal:

```sh
cd backend
# First setup only; edit DATABASE_URL to match the root .env/Compose port.
test -f .env || cp .env.example .env
set -a
. ./.env
set +a
go run ./cmd/api
```

Start the frontend in another terminal:

```sh
cd frontend
npm ci
npm run dev
```

Open http://localhost:5173. Vite proxies `/api` requests to `http://127.0.0.1:8080`. Sign in using a provisioned account. If you open `http://127.0.0.1:5173` instead, change `APP_ORIGIN` to that exact origin.

The API now requires `DATABASE_URL`, a reachable database, and applied migrations. `GET /api/v1/health` remains a public process-liveness check. The drone registry REST API is implemented; normalized telemetry ingestion/history is also available. An ArduPilot MAVLink adapter is available and verified against SITL; The integrated CSV/mock ingestion pipeline provides a labelled simulated DJI fallback; live DJI endpoints still require vendor verification. Mission workflows remain future work. See [the ingestion guide](docs/ingestion-test-infra.md). See [ArduPilot/SITL setup](backend/ARDUPILOT.md). See [telemetry setup and schema](backend/TELEMETRY.md). See [the registry API contract](backend/DRONES.md). See [authentication setup](backend/AUTH.md) to provision the first administrator and accounts for each role.

## Structure

```text
frontend/src/             React application
backend/cmd/api/         API entry point and graceful shutdown
backend/internal/httpapi/ HTTP routing and handler tests
backend/migrations/     Versioned database migrations
backend/scripts/        Migration runner
backend/tests/          Database integration checks
docs/                   Architecture, sprint handoff, review workflow and spike evidence
compose.yaml            Local TimescaleDB service
.github/workflows/      Backend, frontend, database and OpenAPI CI
```

`API_ADDR` overrides the API listen address. Export backend environment variables in your shell; Go does not automatically read `.env`. See `backend/.env.example` for local database and authentication settings. The example credentials match the default Compose configuration; adjust them if your `.env` differs. If the API port changes, set `API_PROXY_TARGET` when starting Vite (for example, `API_PROXY_TARGET=http://127.0.0.1:8081 npm run dev`). Production hosting must serve the frontend and proxy `/api` to the backend on the same origin.

Database credentials in `.env.example` are for local development. Compose binds the database to loopback. Run `./backend/scripts/migrate.sh` after pulling new migrations. It works on both fresh and existing volumes, including volumes initialized by the original scaffold. The runner applies pending SQL files in filename order in one transaction, records their SHA-256 checksums in `schema_migrations`, and serializes concurrent runs with a PostgreSQL advisory lock. Already applied files must not be edited; add a new migration instead. Migrations are forward-only: use a corrective migration or restore a backup to reverse changes.

By default the runner uses `psql` inside the Compose database container. For another database, install `psql` and run `DATABASE_URL='postgres://...' ./backend/scripts/migrate.sh`. The database user must be able to create the TimescaleDB extension and schema objects. The API connects to the database on startup and fails if it is unavailable.

See [the schema documentation](backend/SCHEMA.md) for table relationships, constraints, and the boundary between database integrity and application authorization.

## Checks

```sh
cd backend
go test -race ./...
go vet ./...
go build ./...
```

```sh
cd frontend
npm test
npm run build
```

Database integration checks (with the Compose database running):

```sh
./backend/scripts/migrate.sh
# A second run must skip all applied migrations.
./backend/scripts/migrate.sh
docker compose exec -T database sh -c 'exec psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < backend/tests/schema.sql
```

These checks use disposable fixtures inside a rolled-back transaction. Run them against a development or test database.

To run the PostgreSQL-backed authentication, registry, audit, and telemetry tests locally:

```sh
cd backend
set -a
. ./.env
set +a
TEST_DATABASE_URL="$DATABASE_URL" go test -race ./internal/httpapi -run Integration -count=1
```

Use a development or test database. Tests create an isolated schema, apply the application migrations, exercise HTTP handlers with the PostgreSQL store, then drop the schema. Without `TEST_DATABASE_URL`, regular Go tests skip these integration checks.

CI runs the application checks, authentication/registry/audit/telemetry integration tests, and database migrations/integration checks on pushes and pull requests. Stop the database with `docker compose down`; its named volume persists.

## OpenAPI draft

[backend/openapi.yaml](backend/openapi.yaml) documents the implemented REST/JSON API for NFR-08, including cookie authentication, roles, registry operations, and normalized telemetry. It references the common telemetry schema and clearly identifies remaining NFR-08 work. See [API documentation and validation instructions](backend/API.md). CI validates the specification, examples, route coverage, and DTO/schema field alignment.

## ArduPilot / SITL

The separate `ardupilot-adapter` process reads a configured MAVLink TCP endpoint or UDP listener and sends normalized observations through the existing ingestion store. It is bound to one ArduPilot drone and an active fleet manager in the same organisation. See [backend/ARDUPILOT.md](backend/ARDUPILOT.md) for simulator launch, binding by email/serial number, field mappings, supported counters, health, and test commands.

Select **Show map** in the registry for stored positions, recent trails and telemetry readings. Automatic refresh every five seconds monitors the current page's aircraft. See [the map guide](frontend/MAP.md) for GPS gaps, timestamps and basemap details.

## Sprint 1 platform handoff

See [stack and single-node server decisions](docs/ARCHITECTURE.md), [the R-15 spike result](docs/spikes/R15.md), and [the review workflow](docs/REVIEWING.md). `main` requires a pull request and passing backend, frontend, database, and OpenAPI checks. Other contributors need Omar's code-owner approval; Omar has an account-specific review bypass.

For a walkthrough from UI registration to simulated telemetry, use the [SITL demo and troubleshooting guide](docs/SITL_DEMO.md). Registering a drone creates no connection until a fleet manager selects a source profile and enables it in aircraft details. The API supervises saved connections automatically; see [connector management](docs/CONNECTORS.md). Standalone adapter commands remain available for diagnostics. The fleet table uses manual refresh while the map offers automatic live polling.

## Sprint 1 status and adapter extensions

See [Sprint 1 implementation/evidence status](docs/SPRINT1_STATUS.md), the
[adapter module guide](docs/ADAPTER_MODULES.md), and the
[DJI source contract](docs/DJI_SOURCE_CONTRACT.md). Trusted operator-installed
modules register vendor metadata and use the existing normalized schema; the
registry discovers display/registration choices from its server catalog.

## Daily flight summaries and audit export

Fleet managers can enable **Automatic daily delivery** in **Flight summary**. The setting applies to their organisation and starts disabled. The API checks once a minute and publishes the previous UTC day's report in the app after midnight, normally by 01:00 UTC. If the API was offline overnight, it checks for the most recent completed UTC day when it starts. Disabling delivery keeps the last report and stops future deliveries.

Set `ANTHROPIC_API_KEY` and `FLIGHT_SUMMARY_ANTHROPIC_MODEL` in the backend environment to allow Claude wording. Scheduled reports share aggregate counts with Anthropic when configured. Reports still show recorded figures if Claude is unavailable.

In **Audit history**, **Download CSV** exports all events matching the active organisation and resource filters, including the before and after snapshots.

## Sprint 2/3 administration and reports (Hamza)

Apply new migration `000016_account_invitations.sql`. System administrators can manage organisations and invite their initial managers; fleet managers can manage users and export their own organisation's fleet, missions and maintenance condition. The service-history reader awaits the maintenance module. See [Hamza's contribution and integration guide](docs/HAMZA_CONTRIBUTIONS.md) and [system test evidence and local commands](docs/SYSTEM_TEST_RESULTS.md). The English resource catalogue in `frontend/src/locales/` is the handoff for Arabic/RTL implementation.

## Final sprint integration

See [final integration handoff](docs/FINAL_INTEGRATION.md) for changes, migrations, limitations and release verification.
