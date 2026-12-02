# AirBridge v5.0.0 — delivery report

## Included

- Fixed strict TypeScript compilation by removing the unused API import from `useConnection.ts`, which blocked the frontend, Docker frontend image and GitHub Pages demo build.
- Updated Go to 1.27, the Node CI runtime to 24, the SQLite driver and `golang.org/x/crypto`; govulncheck is pinned to v1.10.0.
- Preserved the v4 fixes for lockfile-free Docker builds and the three-node Compose backend context.
- Added a Diagnostics page for node health, database readiness, response timing, browser connectivity and service-worker status. The page can copy a support report locally.
- Updated app/API version metadata and rotated the service-worker cache namespace to v5.
- Added v4-to-v5 runtime guidance. No database migration is required.

## CI issues and evidence

The supplied GitHub screenshot shows five failed checks but does not include their logs. Static review found an unused import in a TypeScript project configured with `noUnusedLocals: true`; this is a concrete frontend build failure and can also fail Docker and Pages builds that compile the same frontend. The old Go runtime and dependency versions were also behind the current supported toolchain and vulnerability data, so v5 updates them. The exact failure messages for backend tests and the vulnerability scan were not visible and are not claimed as confirmed root causes.

## Validation status

The ZIP was packaged and its archive integrity checked. Automated Go builds, frontend builds, Docker builds, vulnerability scans and test suites were not executed here; GitHub Actions must confirm the workflow results after the v5 files are pushed.
