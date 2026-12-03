# AirBridge v8.0.0 — delivery report

## Corrections included

- Removed the unused `strings` import from auth and `fmt` import from storage.
- Converted `AIRBRIDGE_STORAGE_QUOTA_MB` from `int` to the configured `int64` field.
- Corrected Ed25519 verification APIs to receive message bytes for both peer envelopes and signed LAN beacons.
- Fixed the setup-status handler's request context and corrected the JSON decoder's missing response writer. All decoder call sites now pass the response writer and malformed JSON returns HTTP 400.
- Preserved v7's frontend parser, WebSocket hub, sync clock, owner-cache and heartbeat wiring fixes.
- Updated release metadata to v8.0.0 and rotated the offline shell cache namespace.

## Validation status

- The reported Go compiler errors were mapped directly to source changes.
- Go sources were normalized with a Go formatter implementation and checked for formatter stability.
- `npm ci --no-audit --no-fund` — passed.
- `npm run typecheck` — passed.
- `npm run build` — passed.
- `npm run build:demo` — passed.
- Go, Docker/Compose, GitHub Pages deployment, and govulncheck could not be executed in the available workspace; the configured GitHub Actions remain the required CI validation for those jobs.
