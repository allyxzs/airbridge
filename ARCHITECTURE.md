# AirBridge architecture

AirBridge nodes are self-contained: each runs the Go API, its own SQLite database and content store, and talks to peers it has explicitly authorized. The frontend talks only to its local node, so loss of external internet does not take down local services.

```mermaid
flowchart TB
  subgraph Node
    UI[React PWA] <-->|REST + WS| API[api package]
    API --> Auth[auth + RBAC]
    API --> Store[storage: SHA-256 blobs]
    API --> Engine[sync engine]
    API --> Svc[services: messages, announcements, directory, queues]
    Engine --> Queue[(sync_operations)]
    API --> DB[(SQLite + migrations)]
  end
  Peer[Authorized peer node] <-->|signed hello + catalog| API
  Beacon[UDP LAN beacon] --> API
```

## Module map

`config` reads environment configuration with safe defaults. `database` opens WAL-mode SQLite (single-writer pool) and applies versioned, transactional migrations recorded in `schema_migrations`. `auth` owns users, bcrypt password hashing, HttpOnly session cookies, RBAC and audit. `security` provides the token-bucket limiter, strict CORS/CSP headers and path validation used by every request. `storage` is the content-addressed blob store with deduplication, quota/LRU eviction, protected content and integrity verification. `network` holds the persistent Ed25519 identity, peer registry with approval, signed hello handshake, signed UDP beacon and the heartbeat loop that exchanges content catalogs. `sync` is the durable transfer engine executing `fetch` operations against peers with a full state machine, backoff and recovery. `services` implements messages, announcements, directory and ticket queues. `api` wires everything into HTTP routes, WebSocket events and Prometheus metrics.

## Peer trust model

Every node generates an Ed25519 keypair persisted at `<data>/node.key`; the node ID is the SHA-256 fingerprint of the public key (32 hex). Two nodes communicate only when **each** has registered the other's ID and public key. Every hello exchange carries a fresh nonce signed by the sender; the receiver verifies the signature and that the advertised public key matches the registered one, preventing impersonation and replay. Blob endpoints for peers (`/peer/blobs/{sha256}`) are read-only and serve only content-addressed hashes. This is application-level authenticated exchange — it is not IP mesh routing, and AirBridge does not provide internet access.

## Sync engine

Operations live in `sync_operations` and survive restarts: states `CONNECTING/TRANSFERRING/VERIFYING` are reset to `PENDING` at boot, retries use exponential backoff with an attempt cap, and only a real transfer followed by SHA-256 verification moves an operation to `COMPLETED`. Failed operations remain inspectable with their last error; `sync_history` records every transition.

## Data boundaries

SQLite holds metadata (users, sessions, nodes, library, queue, services, audit). Binary content lives under `<data>/blobs/<xx>/<sha256>`, committed only after digest verification. Per-node storage quotas evict LRU unprotected blobs; protected/essential content is exempt.
