# Contributing to AirBridge

AirBridge values small, reviewable changes that improve resilience for communities with modest hardware. Prefer standard-library solutions, explicit data ownership and offline behavior. New API routes should include OpenAPI documentation, authorization checks, persistence tests and an error state in the frontend.

Please avoid introducing mandatory hosted services, telemetry, opaque build steps or simulated data into real mode. Demonstration data belongs only under `frontend/src/demo` and must be labeled in the interface.

Before opening a change, run the backend tests, frontend checks and the repository's static analysis workflow when those tools are available. Never include `.env`, databases with personal data, private keys or generated dependency directories.
