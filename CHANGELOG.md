# Changelog

## [10.0.0] - 2026-12-14

### Fixed

- Peer transfer actually works: the signed hello now returns the community
  catalog (it was always empty) and `GET /peer/blobs/{sha256}` serves
  community material to approved peers signing the request with Ed25519
  (nonce + timestamp, replay-rejected). It previously answered 503, so no
  fetch could ever complete. Private/unregistered blobs are never advertised
  or served to peers.
- Hello replies are bound to the registered peer identity (node id + public
  key), peer registration validates that the id derives from the public key
  and that the address is a sane http(s) base URL, and `/healthz` + the Nodes
  screen now expose this node's id and public key for registration.
- Login now navigates to the dashboard (it authenticated and stayed on the
  login screen). Demo mode no longer calls the API.
- Private material is private: other users cannot download it or re-register
  it as community (blob ownership, migration 003); uploaded HTML/SVG is served
  as an attachment download, not as a page (stored XSS).
- Storage: dedup restores a missing/truncated file, an upload larger than the
  quota fails without evicting everything first, eviction never removes
  library-referenced or protected content, path checks reject sibling-prefix
  and symlink escapes, orphan cleanup only removes old shard files.
- Sync engine: unknown kinds are rejected instead of silently COMPLETED,
  replicate requires the blob locally, fetch of an already-stored blob
  completes without a peer, transfers verify the hash before commit,
  duplicate active fetches deduplicate, claims are atomic with bounded
  concurrency, cancellations are not overwritten, attempts persist.
- Auth: session tokens are hashed at rest (legacy sessions upgrade in
  place), long passphrases beyond bcrypt's 72 bytes work, usernames are
  validated/trimmed, concurrent first setups cannot both create admins,
  disabled accounts are revealed only after a correct password, sessions are
  capped and expired ones cleaned.
- Community services: ticket numbers are allocated transactionally with a
  unique index (duplicates repaired by migration), calling the next ticket
  finishes the previous one, unknown queues return 404, service directory
  upserts update instead of duplicating, channel names and announcement
  priority/category are validated and normalized.
- Config values are clamped to safe ranges (a negative session TTL or zero
  heartbeat no longer breaks the node); `AIRBRIDGE_SEED_PEERS` removed.
- Beacon announces on the configured port and signs port + timestamp
  (replay defense); a corrupt `node.key` errors instead of silently minting
  a new identity; heartbeat contacts peers immediately and records versions.
- Strict JSON decoding (unknown fields, trailing data, 413 on oversize),
  LIKE wildcards escaped in library search, favorites validate visibility,
  plain OPTIONS is no longer swallowed by CORS, rate-limiter buckets are
  swept, WebSocket broadcast no longer stalls on one slow client.
- Frontend offline queue flushes in creation order, drops permanently
  rejected operations instead of blocking forever, respects the API base URL
  and cannot flush twice concurrently; service worker never caches peer or
  metrics traffic.

### Added

- Peer catalog in the Sync center (`GET /api/v1/peer-catalog`) with one-tap
  fetch; unreachable-node fetches fall into the offline queue.
- Own-identity card on the Nodes screen; `make verify`; committed `go.sum`.

### Improved

- React 19, React Router 7, Vite 8, plugin-react 6, Playwright 1.66;
  go-sqlite3 1.14.55, x/crypto 0.61, x/net 0.65. Keyboard focus visible and
  reduced-motion support. README rewritten in pt-BR with real screenshots.

## [9.5.0] - 2026-12-03

### Fixed

- Converted API tests to exercise `Server.Handler()` for setup, login, authenticated routes, route parameters and peer endpoints, eliminating false 400/401/409 failures caused by bypassing middleware and ServeMux.
- Added the `setup_required` JSON tag to the setup-status test expectation.
- Added explicit JSON tags for library and message request fields, including `blob_sha256`.
- Mapped `http.MaxBytesError` to HTTP 413 so oversized uploads no longer return 500.
- Prevented malformed request bodies from producing duplicate JSON error responses.

### Improved

- Updated v9.5 release metadata and service-worker cache namespace.
- Updated README with a release summary and upgrade notes for v9.5.


## [9.0.0] - 2026-12-03

### Fixed

- Reworked `TestQueuesIssueAndCall` to send requests through the authenticated HTTP router, preserving path parameters and user context and eliminating the empty queue ID foreign-key failure.
- Corrected the storage quota eviction fixture so an unprotected LRU entry can actually be evicted while the protected entry and incoming blob fit within 1 MiB.
- Made orphan cleanup create the blob directory when it does not yet exist; the orphan test also initializes its fixture directory.
- Replaced Gorilla WebSocket v1.5.3 with the upstream fixed commit version `v1.5.4-0.20240701034025-d67f41855da4`, addressing GO-2026-6278.

### Improved

- Updated release, API, demo, service-worker and package metadata to v9.0.0.


## [8.0.0] - 2026-12-02

### Fixed

- Removed unused imports in auth and storage that failed Go package compilation.
- Converted the configured storage quota to `int64`, matching the storage API.
- Changed Ed25519 verification to accept message bytes, fixing both signed peer envelopes and UDP beacon verification.
- Fixed the setup status handler to use its request context.
- Passed the response writer to the shared JSON decoder so malformed requests receive a 400 response instead of referencing an undefined variable.
- Kept the WebSocket hub and heartbeat initialization corrections from v7.

### Improved

- Committed the v8 lockfile metadata and rotated API, demo, OpenAPI, banner and service-worker versions.
- Expanded the delivery report to map each reported v7 compile failure to its correction.


## [7.0.0] - 2026-12-02

### Fixed

- Restored the missing closing parenthesis in the session provider that caused TypeScript TS1005 and blocked frontend, Docker and Pages builds.
- Added the owner cache setter and routed library owner writes through the shared cache instance.
- Fixed sync timestamps to use the database package's UTC clock helper.
- Connected the heartbeat loop to the `PeerClient` instance created during node assembly.
- Restored the missing WebSocket hub implementation with serialized writes, origin validation, ping/pong keepalive and bounded read/write deadlines.
- Committed the frontend lockfile and switched CI and Docker installs to deterministic lockfile-based installation.

### Improved

- Removed the redundant dynamic import warning in the offline queue handling.
- Updated all release metadata and service-worker cache namespace to v7.0.0.
- Expanded backend CI diagnostics and kept formatting, build, vet, race tests and vulnerability analysis as distinct steps.


## [6.0.0] - 2026-12-02

### Fixed

- Pinned the backend Docker builder to the published Go 1.27.4 Alpine 3.24 image and aligned the runtime to Alpine 3.24. CI uses the same Go patch.
- Removed the redundant `go mod download` after `go mod tidy`; the build now reports module-resolution output and avoids a second independent dependency fetch.
- Upgraded GitHub Actions to Node 24 compatible releases, addressing the deprecation warning visible in the v5 workflow run.
- Kept v5's TypeScript import cleanup, current dependency set, diagnostics page and package-script protection for local environment files.

### Improved

- Docker build logs now use plain progress output to expose the actual failing compiler or module line in Actions.
- Rotated API, package, demo, OpenAPI and service-worker metadata to v6.

## [5.0.0] - 2026-12-02

### Fixed

- Removed a stale unused API import from the connection hook that failed strict TypeScript checks, blocking frontend, Docker and Pages builds.
- Updated the Go toolchain, SQLite driver, crypto module and govulncheck to maintained releases to address the obsolete runtime/dependency scan path.
- Kept the v4 fixes for lockfile-free Docker builds and the three-node Compose context.
- Hardened the package script to exclude local `.env.*` files while preserving the safe `.env.example` template.

### Added

- Added a diagnostics screen with live `/healthz` and `/readyz` checks, response latency, browser network status, service-worker state, automatic refresh and a copyable support report.
- Added an explicit v5 service-worker cache namespace so clients replace the previous app shell.

### Changed

- Upgraded CI to Go 1.27 and Node 24 and aligned the backend container with the same Go toolchain.
- Updated API, demo data, frontend metadata and documentation to v5.0.0.

## [4.0.0] - 2026-12-02

### Fixed

- Corrected the frontend Docker build to work when the repository has no `package-lock.json`; the previous wildcard `COPY` failed before its conditional install could run.
- Corrected the three-node Compose build context so the example resolves the shared backend directory from `examples/`.
- Docker CI now prints Compose service status and container logs when a build or smoke check fails, making the failing step diagnosable from GitHub Actions.
- Bumped backend, frontend, OpenAPI and offline-shell version metadata to 4.0.0; the service-worker cache namespace changes so clients refresh the updated shell.

### Improved

- Kept the existing v2 database migration path intact; this release adds no schema migration and preserves existing node data.
- Updated release documentation to distinguish the earlier v3 CI/dependency issues from the v4 Compose correction.

## [3.0.0] - 2026-11-27

### Fixed

- CI: dependency resolution now generates `go.sum` (backend) and `package-lock.json` (frontend) instead of assuming files that were never committed — the root cause of the v2 backend and frontend build failures.
- govulncheck pinned to v1.1.3 (reproducible) instead of `@latest`.
- WebSocket origin checks now honor the configured CORS allow-list instead of accepting all origins.
- Broadcast writes are serialized under a single lock to protect concurrent WebSocket writers.
- Service worker no longer caches API/auth traffic, only cleans `airbridge-*` caches, and falls back correctly for SPA navigation.
- First-admin setup protected by a transaction (concurrent setups cannot both succeed).

### Added

- Modular backend: `internal/{config,database,auth,security,storage,network,sync,services,api}` with transactional versioned migrations preserving v2 data.
- Real peer communication: persistent Ed25519 identities, signed challenge-response hello, peer approval flow, inbound connection limits, heartbeat with catalog exchange, signed UDP LAN beacon.
- Durable sync engine with full state machine (PENDING/CONNECTING/TRANSFERRING/VERIFYING/COMPLETED/RETRYING/FAILED/CANCELLED), exponential backoff, attempt limits, cancellation and restart recovery.
- Storage hardening: quota with LRU eviction, protected/essential content, integrity verification job primitives, orphan cleanup.
- Community services: moderated messages, priority announcements, service directory, offline ticket queues.
- Frontend: eight connected screens, setup wizard, light/dark themes, real connection indicator, offline queue per user with purge on logout, demo mode with labeled banner.
- Docker: full stack compose (backend + nginx frontend), three-node example, non-root images, healthchecks; CI with compose validation and multi-node smoke tests.

### Changed

- Peer authentication moved from shared secrets to Ed25519 public-key verification (peer public keys registered on both sides).
- Sync operations updated by the engine (real transfers), not just re-timestamped.
- Frontend rebuilt around the API client with typed responses and error/loading/empty states on every screen.

### Removed

- v2 monolithic `cmd/airbridge/main.go` implementation (replaced by modular assembly in `internal/api`).

## [2.0.0] - 2026-11-27

Initial modular baseline: Go backend with SQLite, session auth, SHA-256 content store, sync queue foundation, React PWA frontend and demo mode.
