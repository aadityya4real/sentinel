# SENTINEL

SENTINEL is an infrastructure observability and event-intelligence platform that collects host telemetry, stores immutable infrastructure events, streams live updates, and supports historical replay, point-in-time reconstruction, and optional AI analysis.

## Features

- A host agent collects CPU, memory, disk, host, uptime, and timestamp telemetry. Network throughput is not currently collected by the backend.
- Metric ingestion requires a Bearer token and persists metrics and corresponding immutable infrastructure events in PostgreSQL.
- Browser access uses a single-administrator login with backend-managed sessions; agent ingestion continues using its independent Bearer token.
- Redis caches the latest metric and event state.
- A WebSocket endpoint streams live metric updates to the dashboard.
- Events API supports cursor pagination; Replay returns matching events in chronological order, and Time Machine reconstructs host state for a requested point in time from stored events.
- Optional, on-demand incident analysis uses an OpenAI-compatible provider and stored event evidence.
- Explicit mock/demo mode supports mocked dashboard responses and a mock stream for frontend development. Login still requires the backend auth service, and AI analysis never falls back to fabricated results.

## Architecture

```text
Agent
  ↓ authenticated HTTP
API
  ├── PostgreSQL
  │    ├── Metrics
  │    └── Infrastructure Events
  │           ├── Replay
  │           ├── Time Machine
  │           └── Optional on-demand AI analysis
  ├── Redis (latest-state cache)
  └── WebSocket
        ↓
     React Dashboard
```

The Go API validates and stores submitted telemetry, updates the Redis latest-state cache, and broadcasts live metric updates. PostgreSQL is the source for historical event queries. Replay and the point-in-time Time Machine API query stored events when requested; the current Time Machine playback page reads bounded per-host metric history. There are no periodic snapshots or background AI workers. The React/Vite frontend reads dashboard, host history, event, replay, and Time Machine APIs and consumes the WebSocket stream.

The agent samples aggregate CPU over a 250 ms window, then collects a full snapshot every five seconds. It sends the snapshot over HTTP with the configured Bearer token and retries transient delivery failures up to three times. The API validates host, timestamp, percentages, capacities, and optional GPU values before an atomic PostgreSQL transaction writes the metric row and matching immutable metric event. Latest host inventory and history APIs read PostgreSQL. Redis keeps a five-minute latest-state projection, but a Redis write failure does not undo a committed metric; Redis is not the source used by the history query. WebSocket delivery is best effort after persistence. Host active status is calculated from the newest stored collection timestamp, with a 30-second freshness window.

The Compose file starts PostgreSQL and Redis for local development. The backend and agent are Go processes started separately, and the frontend is a Vite development server.

## Requirements

- Go version declared in `backend/go.mod` (Go 1.25.2)
- Node.js and npm
- Docker Engine with the Docker Compose plugin

## Setup from a clean checkout

1. Clone the repository and enter it:

   ```bash
   git clone https://github.com/aadityya4real/sentinel.git
   cd sentinel
   ```

2. Configure development values. Copy `.env.example` to `.env`, then replace all secret placeholders. Generate independent random values for `SENTINEL_API_TOKEN` and `SENTINEL_ADMIN_PASSWORD` with `openssl rand -hex 32`; the API token is shared only between backend and agent, while the administrator secret is used only for browser login. Both must be at least 32 characters. Keep the PostgreSQL password consistent between Compose and the backend process. Set `SENTINEL_ALLOWED_ORIGINS` to the exact frontend origins you use (the default list covers local development). Redis authentication is optional for local development; if `REDIS_PASSWORD` is set, use the same value for the backend.

   ```bash
   cp .env.example .env
   cp frontend/.env.example frontend/.env
   ```

3. Start PostgreSQL and Redis and confirm Compose accepts the configuration:

   ```bash
   docker compose config --quiet
   docker compose up -d
   docker compose ps
   ```

   Both data-store ports bind to loopback on the host. The development host ports default to PostgreSQL `55433` and Redis `56380` to avoid colliding with common local service ports; override `POSTGRES_PORT` or `REDIS_PORT` if needed. The Compose health checks report readiness.

4. Start the backend in a terminal. The Go process does not automatically load `.env`; export its settings into the process environment first. With Bash:

   ```bash
   set -a
   . ./.env
   set +a
   cd backend
   go run ./cmd/server
   ```

   The API listens on `http://localhost:8080` by default.

5. Start an agent in another terminal. Give the agent only its API URL and the ingestion token; do not export the administrator or AI credentials into the agent process:

   ```bash
   export SENTINEL_API_URL=http://localhost:8080
   export SENTINEL_API_TOKEN='paste-the-same-random-ingestion-token-used-by-the-backend'
   cd backend
   go run ./cmd/agent
   ```

   The agent defaults to `http://localhost:8080`; `SENTINEL_API_URL` can point it at another API. Remote agent endpoints must use HTTPS.

   On Windows PowerShell 5.1, the repository includes a launcher that loads `backend/.env.agent-token` relative to the script directory, so it works regardless of the current directory. From the repository root, run:

   ```powershell
   .\backend\start-agent-windows.ps1
   ```

   To validate the token file and executable without launching the agent, add `-PreflightOnly`.

6. Start the frontend in another terminal:

   ```bash
   cd frontend
   npm ci
   npm run dev
   ```

   Open the URL printed by Vite (normally `http://localhost:3000`). In live mode the Vite proxy forwards API and WebSocket requests to the local backend.

### Environment loading

The root `.env` is read by Docker Compose for `${...}` substitutions. Go does not load that file: export the values into the backend and agent process environments as shown above, or configure them through your process manager. `SENTINEL_DASHBOARD_EXCLUDED_HOSTS` optionally accepts a comma-separated list of exact hostnames to omit from dashboard overview counts and the latest host inventory. It does not remove or hide metric history and does not automatically hide stale hosts. For a local database seeded with the current integration fixtures, the observed fixture names can be excluded with `collector-integration-test,event-store-integration-test,redis-cache-verification,redis-monitor-test`. The setting is empty by default. `frontend/.env` is read by Vite; only `VITE_` variables are available to browser code, and their values are public in the built frontend. Never put server secrets in frontend variables. Open the frontend and sign in with `SENTINEL_ADMIN_PASSWORD`; the browser receives an HttpOnly session cookie and never receives the administrator credential after login, `SENTINEL_API_TOKEN`, or the provider key. Local development uses a non-Secure cookie over localhost; production requires HTTPS and uses a Secure `__Host-` cookie.

The root `.env.example` is the canonical reference for application, agent, authentication, CORS, PostgreSQL, Redis, AI, and frontend variables. `frontend/.env.example` contains only the Vite subset used by the frontend.

## Mock and live modes

Set `VITE_USE_MOCK_DATA=true` in `frontend/.env` for mocked dashboard responses and a mock stream during frontend development. The backend auth service must still be running so the administrator can sign in, and AI requests always use the real protected backend route. Set `VITE_USE_MOCK_DATA=false` for live mode. Live mode uses the real API, PostgreSQL-backed data, WebSocket, and agent telemetry; it reports backend failures instead of silently falling back to fabricated telemetry.

## Live Demo

1. Start PostgreSQL and Redis with `docker compose up -d` and wait for both health checks.
2. Export the root `.env` values into the backend terminal and start `go run ./cmd/server` from `backend`.
3. In another terminal, export the same token and API URL, then start `go run ./cmd/agent` from `backend`.
4. Start the frontend with `npm ci && npm run dev` from `frontend`, with `VITE_USE_MOCK_DATA=false`.
5. Sign in using `SENTINEL_ADMIN_PASSWORD`, then open the dashboard and show the host’s CPU, memory, and disk telemetry and the live stream status.
6. Show the generated infrastructure events, then open the host details page for metric history.
7. Use Replay to review the host’s chronological event history and Time Machine to inspect state at a selected time that has stored telemetry.
8. If the backend has AI configured, optionally request on-demand analysis for a host and time window containing events. AI is not required for the rest of the demo.

## AI analysis

AI is optional and is not required for core collection, storage, dashboarding, event history, Replay, or Time Machine. When enabled, an authenticated administrator can request analysis on demand through an OpenAI-compatible API. Keep `AI_API_KEY` in the backend process environment. A remote provider URL must use HTTPS; HTTP is accepted only for loopback endpoints in non-production configuration. SENTINEL does not run background or continuous AI analysis and does not provide alerting. Browser requests use the backend-managed session and a CSRF token; the browser never receives the AI provider key or `SENTINEL_API_TOKEN`.

## Security

- Metric and event ingestion use a shared Bearer token. Configure `SENTINEL_API_TOKEN` to a random secret of at least 32 characters for the backend and agent; browser sessions do not replace this agent credential.
- Browser login uses a separate high-entropy `SENTINEL_ADMIN_PASSWORD` of at least 32 characters, configured only in the backend process environment. Login failures receive per-IP exponential backoff and a global rate ceiling. Do not commit the secret.
- The backend issues opaque in-memory sessions with an eight-hour default absolute lifetime (configurable from 15 minutes to 24 hours). Logout revokes the active session and closes its live WebSocket. Restarting the single backend instance invalidates all sessions; multiple backend instances require shared session storage and are not supported by this design.
- Browser dashboard, events, Replay, Time Machine, AI, and WebSocket routes require a valid session. Health and the API landing page remain public. Cookie-authenticated mutations require an exact allowlisted Origin and a session-bound CSRF token. Session cookies are HttpOnly, SameSite=Lax, have no Domain, and are Secure with the `__Host-` prefix in production.
- Production deployments must use HTTPS and should route the frontend, API, and WebSocket through the same origin. Configure `SENTINEL_ALLOWED_ORIGINS` exactly. Set `SENTINEL_TRUSTED_PROXIES` only to proxy IPs/CIDRs that connect directly to the backend; forwarded IP headers are ignored otherwise.
- `SENTINEL_ALLOWED_ORIGINS` is a comma-separated allowlist of exact browser origins. The middleware applies CORS checks, and browser WebSocket requests with an Origin are checked against the same allowlist. Origin checks are not authentication; non-browser WebSocket clients may omit Origin.
- Health and the landing page are public. Dashboard, event reads, Replay, Time Machine, AI analysis, and browser WebSocket access require an administrator session.
- Use HTTPS for remote agent and AI provider endpoints. Keep all server credentials on the backend.
- Vite `VITE_*` values are public/browser-visible. Never put API tokens, database passwords, Redis passwords, or AI keys there.
- PostgreSQL and Redis should not be publicly exposed. Compose binds their development ports to `127.0.0.1`; use private networking and production-grade credentials for shared deployments.

## Testing and verification

Backend unit and package tests, plus static analysis:

```bash
cd backend
go test ./...
go vet ./...
```

PostgreSQL storage integration tests are opt-in. Set `SENTINEL_TEST_DATABASE_URL` to a disposable test database connection before running `go test ./...`; they verify ingestion idempotency and dashboard inventory/history filtering. Without that variable, the tests skip.

Frontend production build and TypeScript check:

```bash
cd frontend
npm test
npm run build
npm run typecheck
npm run security:public-secrets
```

Compose configuration validation:

```bash
docker compose config --quiet
```

## Project structure

```text
sentinel/
├── backend/
│   ├── cmd/             # API server and host agent entry points
│   └── internal/        # API, collection, storage, replay, AI, and server packages
├── frontend/
│   └── src/             # React pages, components, API clients, and explicit demo data
├── docker-compose.yml   # Local PostgreSQL and Redis services
├── .env.example         # Canonical environment-variable reference
└── README.md
```

## Current limitations

- Network throughput is not currently collected.
- Host identity is currently the reported hostname. Two separate machines reporting the same hostname share one database identity, while a hostname change creates a new identity and history. Unique machine identity requires an additive protocol and storage design.
- Backend session state is in memory and supports one backend instance only.
- AI analysis is optional and runs only when requested.
- A Windows host and its WSL2 guest can report the same passed-through physical GPU as separate host telemetry. SENTINEL keeps host histories isolated and does not currently reconcile physical devices across hosts; do not sum those rows as a physical GPU inventory.
- Dashboard overview and latest host inventory exclude only exact names configured by `SENTINEL_DASHBOARD_EXCLUDED_HOSTS`. Metric history and WebSocket broadcasts remain unfiltered; the frontend now updates only hosts already present in the filtered inventory.
- Backend startup applies pending non-empty embedded migrations automatically. Empty migration files are skipped and not entered in the ledger. Review and back up the target database before starting a backend version that adds a migration.
- Time Machine replays stored rows from the per-host metrics history API. It does not interpolate missing samples. The range is limited to seven days and 1,000 returned samples; CPU per-core use, CPU model/frequency, swap, platform, and architecture are not in the stored metric schema. GPU sensor values absent from older snapshots remain unavailable.
- GPU support depends on platform and driver interfaces. NVIDIA NVML is loaded optionally; Intel telemetry is best-effort via Windows DXGI/WMI counters or Linux i915 DRM/PMU and hwmon interfaces. Missing drivers, permissions, or sensors can leave readings absent. Real hardware and driver combinations still require manual verification.
- Migration `003_create_servers_and_events.sql` creates legacy tables unused by current runtime code. Existing deployment data status is unknown, so cleanup requires a deployment-specific data decision; migration 003 remains unchanged.
- The frontend development dependency tree still has `braces` (high) and `postcss-selector-parser` (moderate) advisories through Tailwind 3's build toolchain. Production dependencies have no known advisories. Current npm remediation requires moving to Tailwind 4, a major compatibility change, so these development-only issues remain documented.

## Dependency audit

Run `npm audit --omit=dev` in `frontend` to audit production dependencies. The remaining `braces` and `postcss-selector-parser` advisories are in the development-only Tailwind toolchain; npm's suggested fix requires upgrading to Tailwind 4, so that major compatibility change is not performed as part of this demo preparation.

## License

MIT
