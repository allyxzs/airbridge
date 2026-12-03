# AirBridge v9.5.0 — delivery report

## Corrections included

- API integration tests now traverse the real router for authentication, route variables and middleware behavior.
- Fixed the setup-status test's JSON field mapping.
- Added explicit JSON tags to library and message request models.
- Uploads exceeding `http.MaxBytesReader` limits now return HTTP 413. Malformed JSON returns one structured error response.
- Updated package, API, demo, OpenAPI and service-worker metadata to v9.5.0; refreshed README and upgrade notes.

## Validation status

- `npm ci --no-audit --no-fund` — passed.
- `npm run typecheck` — passed.
- `npm run build` — passed.
- `npm run build:demo` — passed.
- Backend tests and Docker were not run in this workspace because the Go and Docker executables are unavailable here. Run the backend and Docker GitHub Actions before treating the Go suite as green.
