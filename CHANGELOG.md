# Changelog

## [2.0.0] - 2026-11-27

### Added

- Go backend with SQLite persistence, node identity, authenticated sessions and role-based access.
- Real health, metrics, content, file transfer, sync queue and WebSocket endpoints.
- SHA-256 content-addressed storage with deduplication and resumable HTTP range downloads.
- mDNS discovery hook and explicit authorized manual peer registration.
- React, TypeScript and Vite frontend with dashboard, nodes, library, files and sync views.
- Offline-first PWA shell with service worker and IndexedDB operation queue.
- Docker Compose for one node and a three-node local demonstration.
- OpenAPI document, migrations, security model, structured logs and GitHub Actions.
- Static GitHub Pages demonstration mode with explicitly labeled demo data.

### Changed

- Replaced the v0.1.0 visual-only dashboard with a real API-connected application shell.
- Preserved the original harbour-at-dusk visual language: deep blue, sand, coral and teal.

### Known limitations

- libp2p transport and full application-level relay are isolated behind the peer adapter; the included baseline uses authenticated HTTP peer exchange so it remains buildable on modest systems.
- OS-level internet gateway shaping is not included; application transfers use a token bucket only.
- End-to-end Playwright and multi-container smoke tests are authored but not executed in this environment.
