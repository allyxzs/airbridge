# AirBridge v9.0.0 — delivery report

## Corrections included

- Queue integration test requests now pass through `Server.Handler()`, so route IDs and authenticated user context are populated as they are in production.
- The quota eviction test uses realistic sizes and checks both protected retention and eviction of the unprotected item.
- `RemoveOrphans` creates the blob root on first use, and the test prepares the fixture path.
- Gorilla WebSocket is pinned to the upstream version identified as fixed for GO-2026-6278.
- Updated release metadata, README, changelog, upgrade notes and service-worker namespace to v9.0.0.

## Validation status

- The failure scenarios from the supplied CI screenshots were traced to the test fixtures, filesystem initialization and vulnerable dependency version.
- The frontend checks are unchanged from v8; Go tests and govulncheck could not be run in this workspace because the Go toolchain is unavailable. Run the backend workflow to confirm those checks in GitHub Actions.
- Docker build was not executed locally; its backend compile step depends on the corrected Go source and dependency pin.
