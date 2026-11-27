# AirBridge architecture

AirBridge v2 is a node-local system. Every node owns its SQLite database and content store. The HTTP API is the local control plane; the peer adapter exchanges authorized node heartbeats, content manifests and sync operations. The frontend talks to the local node only, so loss of external internet does not make the local services unavailable.

```mermaid
flowchart LR
  Browser[PWA / React] <-->|REST + WebSocket| API[Go API]
  API --> DB[(SQLite per node)]
  API --> Store[SHA-256 content store]
  API --> Queue[Durable sync queue]
  Peer[Authorized peer adapter] <-->|mDNS/manual HTTP exchange| API
  Gateway[Optional authorized internet gateway] --> Peer
```

The baseline deliberately does not claim IP-level mesh routing. Peer communication is application-level and authenticated with per-node bearer tokens. mDNS is optional discovery; manual peer addresses remain available for container deployments where multicast is unavailable.

## Data boundaries

`users`, `sessions`, `nodes`, `blobs`, `library_items`, `sync_operations`, `audit_events` and `transfers` are stored in SQLite. Binary content is stored outside SQLite under a hash-derived path. A blob is committed only after its SHA-256 digest is verified.

## Resilience

Sync operations are idempotent by operation ID and survive process restarts. The worker applies exponential backoff, records attempts and retains failed operations for inspection. HTTP range requests make downloads resumable.
