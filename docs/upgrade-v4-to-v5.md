# AirBridge v4 to v5

AirBridge v5 adds the Diagnostics screen and updates the build toolchains. It does not change the SQLite schema, so existing node data and database files remain compatible.

## Runtime requirements

- Go 1.27.4 or newer for local backend builds.
- Node.js 24 or newer for frontend development.
- Docker Compose users can use the updated project images.

## Existing installations

Keep the current `AIRBRIDGE_DATA_DIR` volume when replacing the container or binary. Back up the data directory before upgrades as part of normal operations. The new app shell has a fresh service-worker cache namespace and will download its static files again after the update.

No credential changes are required. Diagnostics checks `/healthz` and `/readyz`; it does not send node data to a third party.
