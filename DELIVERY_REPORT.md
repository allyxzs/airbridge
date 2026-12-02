# AirBridge v6.0.0 — delivery report

## Included

- Pinned backend CI and Docker builder to Go 1.27.4; the builder and runtime use Alpine 3.24.
- Removed a redundant module download from the Docker build and enabled plain Docker build output for actionable CI logs.
- Updated checkout, setup-go, setup-node, artifact and Pages Actions to Node 24 compatible releases.
- Preserved the v5 Diagnostics page, TypeScript import fix, dependency updates, and package exclusion for local `.env.*` files.
- Updated API, app, demo, OpenAPI and service-worker metadata to v6.0.0.

## CI failure evidence

The supplied run screenshot confirms that the Docker workflow failed at “Build backend image” and that several checks failed, but the compiler output itself is not visible. The v6 image and toolchain are now explicitly aligned, redundant module resolution is removed, and the workflow is configured to show full Docker build output. The exact underlying backend compile error cannot be confirmed from the supplied image alone.

## Validation status

The ZIP was packaged and its archive integrity checked. Builds, tests, Docker image creation, deployment and vulnerability analysis were not executed in this environment. The updated Actions need to run on the repository to confirm the fixes.
