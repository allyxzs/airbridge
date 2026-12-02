# AirBridge v5 to v6

AirBridge v6 retains the v5 schema and Diagnostics page. No database migration is required. Existing data remains in the same `AIRBRIDGE_DATA_DIR` volume.

## Build toolchain

Use Go 1.27.4 or newer for local backend builds. The Docker builder uses Go 1.27.4 and the matching Alpine 3.24 runtime. The GitHub Actions now target Node 24 compatible action releases; GitHub-hosted runners provide the required runtime.

The service worker uses a new cache namespace and will fetch the v6 app shell after deployment. Keep the existing data volume and make a routine backup before replacing production containers.
