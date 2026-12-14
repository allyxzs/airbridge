# AirBridge v10.0.0 — delivery report

## Corrections included

- Peer transfer works end to end: signed hello returns the community catalog
  (was empty) and signed peer downloads serve community material (was 503).
  Private/unregistered material is never advertised or served to peers, and
  private blobs are no longer downloadable or re-registerable by other users.
- Login navigates to the dashboard; demo mode stops calling the API.
- Storage dedup restores missing files; quota failures no longer evict the
  whole store or library content; path/symlink escapes rejected.
- Sync engine rejects unknown kinds, verifies hashes before commit,
  deduplicates active fetches and claims work atomically.
- Sessions hashed at rest, long passphrases supported, setup race closed,
  ticket numbers transactional, config clamped, beacon signed on the
  configured port, corrupt node keys surface as errors.
- Peer catalog UI with one-tap fetch and offline-queue fallback; own-identity
  card; React 19 / Router 7 / Vite 8; committed `go.sum`; `make verify`.

## Validation status (local, this workspace)

- `go vet ./...` — clean. `go test ./... -count=1 -race` — all packages pass.
- Two real nodes: mutual registration, catalog exchange via heartbeat, signed
  fetch through the durable queue, byte-identical download, private material
  never advertised — passed. Real UI screenshots taken against node B
  (login, dashboard, sync/catalog, library, nodes, queues, mobile overflow 0).
- `npm run typecheck`, `npm run build`, `npm run build:demo` — passed.
- Not run locally: Docker image builds and the Playwright e2e suite (no
  Docker/browser download in this executor) — GitHub Actions covers both.
