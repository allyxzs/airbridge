# Contributing to AirBridge

AirBridge values small, reviewable changes that improve resilience for communities on modest hardware. Prefer standard-library solutions, explicit data ownership and offline-first behavior.

## Ground rules

Every API route needs: OpenAPI documentation, an authorization check (route middleware plus resource-level checks where relevant), validation of inputs, and a corresponding frontend state (loading, error, empty). Demo data belongs only under `frontend/src/demo` and must stay labeled in the UI. Never commit `.env`, databases with personal data, node keys or lockfile hacks; generated dependency files (`go.sum`, `package-lock.json`) **should** be committed once generated.

## Before opening a change

Run `gofmt`, `go vet`, `go test ./... -race` under `backend/`, and `npm run typecheck && npm run build && npm run build:demo` under `frontend/` when tools are available. Update `CHANGELOG.md` and, for behavior changes, `ARCHITECTURE.md` or `SECURITY.md`. Keep the delivery report honest: if a feature is partial, say so in code comments and docs.
