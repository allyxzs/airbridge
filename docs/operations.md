# Operations notes

## Backup and restore

Stop the node (or ensure no writes), then copy the data directory. `scripts/backup.sh <data-dir> <output-dir>` creates a timestamped tar.gz of the SQLite database and blob store. Restore by extracting into an empty data directory before starting the node. Verify restores by running the node against the restored directory and checking `/healthz` plus `/readyz`.

## Graceful shutdown

The HTTP server uses read/write/idle timeouts. Stop the container with `docker compose stop` (SIGTERM); in-flight requests finish within the timeout window. SQLite runs in WAL mode, so a killed process recovers on next open.

## Offline behavior in the browser

Service workers require HTTPS or localhost. When the local node is unreachable, the PWA serves the cached shell and queues operations in IndexedDB; queued operations flush when the node responds again. Absence of external internet and unavailability of the local node are distinct states and are never conflated in the interface.

## mDNS in containers

Multicast discovery frequently fails across Docker bridges. Register peers manually using service names or host IPs; the three-node example compose file documents this.
