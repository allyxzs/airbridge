# AirBridge v9.5.0

> Community network infrastructure — local knowledge, communication and authorized peer transfer that survives without the internet.

<div align="center">
  <img src="assets/airbridge-mark.svg" width="104" alt="AirBridge logo" /><br /><br />
  <img src="assets/banner.svg" width="920" alt="AirBridge v9.5.0 banner" /><br /><br />
  <img src="https://img.shields.io/badge/version-v9.5.0-ff6f59?style=flat-square&labelColor=10303f" alt="Version" />
  <img src="https://img.shields.io/badge/backend-Go%201.27-3fd0c9?style=flat-square&labelColor=10303f" alt="Go backend" />
  <img src="https://img.shields.io/badge/frontend-React%20%2B%20TS%20%2B%20Vite-f4b860?style=flat-square&labelColor=10303f" alt="Frontend" />
  <img src="https://img.shields.io/badge/storage-SQLite%20%2B%20content%20store-ede4d3?style=flat-square&labelColor=10303f" alt="Storage" />
  <img src="https://img.shields.io/badge/license-MIT-ede4d3?style=flat-square&labelColor=10303f" alt="MIT" />
</div>

## The problem

When the internet is slow, metered or absent, communities lose access to learning materials, local services and each other. AirBridge keeps an independent local layer alive: every node stores content, runs services and exchanges authorized data with nearby nodes — all without depending on external connectivity.

## What changed in v9.5

Version 9.5.0 fixes the remaining backend test failures reported after v9. Authenticated API tests now use the router so session context and path parameters are populated. Setup status tests decode the documented `setup_required` field, library and message request structs declare explicit JSON names, malformed JSON produces one structured error response, and oversized request bodies map to HTTP 413. The service worker cache namespace is refreshed for this release.

## What changed in v9

Version 9.0.0 fixes the failing queue integration test by exercising queue routes through the authenticated HTTP router. The storage quota test now uses an eviction scenario that can fit within the configured 1 MiB quota, and orphan cleanup initializes a missing store directory safely. The vulnerable Gorilla WebSocket version is replaced with the upstream commit version marked fixed by the Go vulnerability database.

## What changed in v8

Version 8.0.0 resolves the exact backend and Docker compilation errors reported from v7: unused imports, the quota integer width mismatch, Ed25519 message types, missing request/response variables, and JSON decoder error handling. It also keeps the v7 WebSocket lifecycle fixes and deterministic frontend install. The release metadata and service worker cache now use v8.

## What changed in v7

Version 7.0.0 fixes the strict TypeScript parse failure, missing sync clock reference, missing owner-cache method, and broken heartbeat wiring. It restores the WebSocket hub with serialized writes, ping/pong liveness checks and bounded read/write deadlines. Docker and CI now use a committed npm lockfile, deterministic frontend installs, aligned Go toolchains, explicit build/test stages and more useful failure diagnostics. The service-worker cache is versioned to replace stale v6 shells.

## What changed in v6

The v6.0.0 release pins the backend image and CI to Go 1.27.4 with matching Alpine 3.24 stages. It also updates the GitHub Actions to Node 24 compatible releases and makes Docker build output show compiler and dependency details when a build fails.

## What changed in v5

The v5.0.0 upgrade fixes strict TypeScript compilation, refreshes the Go and Node toolchains and adds an operational diagnostics screen for live health, database readiness, response timing and offline shell status. A support report can be copied from the screen without exposing credentials.

## What changed in v4

The v4.0.0 correction fixes two Docker workflow blockers: the frontend image now builds from a checkout without a generated lockfile, and the three-node Compose example resolves the backend build context from `../backend`. CI now emits service state and container logs on failure, and the app, API, and offline cache identify themselves as v4. Existing databases remain compatible; this release introduces no schema migration.

## What changed in v3

The v2 release shipped modules but failed CI on reproducible dependency files and kept most logic in one file. v3 turns AirBridge into a modular system: a refactored Go backend (auth, storage, network, sync, services, api packages), a **real peer transfer engine** with Ed25519-signed handshakes, a durable sync state machine (PENDING→CONNECTING→TRANSFERRING→VERIFYING→COMPLETED with RETRYING/FAILED/CANCELLED), versioned SQLite migrations that preserve v2 data, a hardened security layer (rate limiting, CORS allow-list, resource-level authorization) and a rebuilt frontend with nine connected screens, theming and offline queueing.

![Network flow](assets/network-flow.svg)

## Architecture

```mermaid
flowchart LR
  UI[React PWA] <-->|REST + WebSocket| Node[Go node]
  Node --> SQLite[(SQLite + migrations)]
  Node --> Blobs[SHA-256 content store]
  Node --> Queue[Durable sync engine]
  Node <-->|signed hello + catalog| Peer[Authorized peers]
  Beacon[UDP LAN beacon] --> Node
```

Peer communication is application-level: authenticated with per-node Ed25519 identities (challenge-response on every hello), not IP mesh routing, and AirBridge never claims to provide internet access. Discovery uses a signed UDP LAN beacon plus manual peer registration for restrictive networks.

### Highlights

- **Identity:** persistent Ed25519 node key; ID derived from the public key.
- **Transfers:** real peer-to-pull `fetch` operations; content verified by SHA-256 before completion; resumable downloads via HTTP ranges.
- **Storage:** deduplication, LRU eviction with protected/essential content, quota, integrity verification, orphan cleanup.
- **Sync engine:** persistent queue, exponential backoff, attempt limits, cancellation, restart recovery, history.
- **Community services:** messages with moderation, priority announcements, service directory and offline ticket queues.
- **Security:** bcrypt, HttpOnly/SameSite cookies, RBAC (admin/operator/moderator/user/visitor), rate limiting, strict CORS/CSP, peer allow-list with signature verification.
- **Observability:** `/healthz`, `/readyz`, Prometheus metrics, structured JSON logs, audit trail.
- **Frontend:** dashboard, nodes, library, sync, messages, announcements, services, queues, diagnostics + login/setup; light & dark themes; PWA shell with safe service worker.

## Quick start

Requirements: Go 1.27.4+, Node 24+, or Docker with Compose.

```bash
# Full stack (backend + UI through the proxy)
docker compose up --build
# UI: http://localhost:8088 — first visit opens administrator setup

# Local development
cd backend  && AIRBRIDGE_HTTP_ADDR=:8080 go run ./cmd/airbridge
cd frontend && npm install && npm run dev
```

The first-run setup flow creates the administrator locally; no default credentials exist anywhere in the code or docs. See `.env.example` for configuration.

## Three-node demonstration

```bash
docker compose -f examples/three-node-compose.yml up --build
# nodes on :8081 :8082 :8083 — register peers via the UI using each
# node's ID + public key (GET /healthz) and its reachable address.
```

Broadcast discovery may not cross container bridges; manual peer registration is the reliable path and is fully supported.

## Public demonstration

The GitHub Pages build serves the real React frontend in explicitly labeled demo mode with illustrative data: **https://allyxzs.github.io/airbridge/**. Pages hosts only the static demo — the Go backend and SQLite do not run there; real deployments use Docker, a self-hosted binary, or both.

## Documentation

`ARCHITECTURE.md` (modules, data flow), `SECURITY.md` (threat model), `docs/migration-v2-to-v3.md` (legacy upgrade path), `docs/upgrade-v4-to-v5.md` (v5 runtime notes), `docs/operations.md` (backup/restore, graceful shutdown), `openapi.yaml` (API), `CHANGELOG.md` (release history), `DELIVERY_REPORT.md` (release contents and validation status).

## Limitations (honest boundary)

Peer exchange is application-level HTTP authenticated with Ed25519 — not libp2p transport and not IP mesh routing. There is no OS-level internet sharing/QoS, no full-text media transcription, and mDNS is represented by the signed UDP beacon (cross-subnet discovery needs manual peers). Frontend typecheck and production/demo builds were executed for this release. Backend compilation and container builds must still be confirmed in GitHub Actions; see `DELIVERY_REPORT.md` for the validated/unvalidated breakdown.

## License

MIT. AirBridge is not an emergency, medical or official weather system. Only distribute content and connectivity the community is authorized to share.

