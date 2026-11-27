# Operations

## Backup and restore

Stop the node or pause writes, then run `scripts/backup.sh <data-dir> <out-dir>` to tar the SQLite database and blob store. Restore into an empty data directory before starting the node; verify with `/healthz` and `/readyz` plus a dashboard check. Schedule backups before every upgrade.

## Graceful shutdown

The HTTP server uses staged timeouts (read 60s, write 120s, idle 120s) and `SIGTERM` triggers `server.Shutdown` with a 15s grace period; the sync engine and heartbeat stop via context cancellation. SQLite WAL mode recovers cleanly from harder kills.

## Migrations

Migrations run at startup in order, one transaction each, recorded in `schema_migrations`. A failed migration aborts startup with the failing version in the log. See `docs/migration-v2-to-v3.md` for the v2→v3 path.

## Browser offline behavior

Service workers require HTTPS or localhost. When the local node is unreachable the PWA serves the cached shell and queues operations in IndexedDB (namespaced per user, purged on logout); queued work flushes on reconnect. External-internet loss and local-node loss are distinct states shown separately in the UI.

## Peer registration

Each side registers the other: node ID (32 hex from `GET /healthz`), public key (64 hex from the same endpoint) and reachable address. Signatures are verified on every hello; mismatched keys are rejected.
