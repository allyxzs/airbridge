# AirBridge v2.0.0

> Community network infrastructure for local knowledge, communication and authorized connectivity.

<div align="center"><img src="assets/airbridge-mark.svg" width="112" alt="AirBridge logo"><br><br><img src="assets/banner.svg" width="960" alt="AirBridge community network banner"><br><br><img src="https://img.shields.io/badge/version-v2.0.0-ff6f59?style=flat-square&labelColor=10303f" alt="Version 2.0.0"> <img src="https://img.shields.io/badge/backend-Go-3fd0c9?style=flat-square&labelColor=10303f" alt="Go backend"> <img src="https://img.shields.io/badge/frontend-React%20%2B%20TypeScript-f4b860?style=flat-square&labelColor=10303f" alt="React frontend"> <img src="https://img.shields.io/badge/license-MIT-ede4d3?style=flat-square&labelColor=10303f" alt="MIT license"></div>

## The problem

Communities with unreliable or absent external connectivity can lose access to learning materials, local services and communication at the exact moment they are most useful. AirBridge keeps an independent local layer alive: a node can serve previously stored content, local messages and community services without waiting for the internet.

## What v2 adds

AirBridge v2 replaces the v0.1.0 static dashboard with a modular Go + SQLite node, a React/TypeScript PWA and an explicit separation between real mode and static demonstration mode. Nodes have persistent identities, authorized peer records, durable operations, content-addressed storage, resumable transfers, health endpoints and live dashboard events.

![Network flow](assets/network-flow.svg)

### Core capabilities

- Persistent per-node identity and SQLite storage.
- Authorized node registration, heartbeat records and reconnect-friendly peer configuration.
- SHA-256 content store with deduplication, integrity verification and resumable downloads.
- Offline library metadata, search, favorites and availability indicators.
- Durable sync queue with retries, backoff and restart recovery.
- Application-level token bucket for AirBridge transfer limits.
- Session authentication, bcrypt password hashing, roles and audit events.
- REST API, WebSocket events, OpenAPI document and Prometheus-compatible metrics.
- Installable PWA shell with service worker and IndexedDB offline operation queue.
- Docker one-node and three-node examples; manual peer addresses work where container multicast does not.

## Architecture

```mermaid
flowchart LR
  UI[React PWA] <-->|REST / WebSocket| Node[Go AirBridge node]
  Node --> SQLite[(SQLite)]
  Node --> Blobs[Content store]
  Node --> Queue[Sync queue]
  Node <-->|Authorized peer exchange| Peer[Local peer]
  Gateway[Optional authorized gateway] --> Node
```

The baseline is deliberately honest about its boundary: peer communication is application-level authenticated HTTP with an mDNS discovery hook and manual addresses. It is not IP-level mesh routing. The libp2p adapter is the next transport boundary and is documented in `ARCHITECTURE.md`.

## Quick start

The repository contains a Go service and a Vite frontend. Run the backend from `backend/` with the environment in `.env.example`. Run the frontend from `frontend/` and point `VITE_API_BASE_URL` at the node API. Docker Compose provides a reproducible one-node setup and a three-node local network example.

The first-run setup endpoint creates the initial administrator locally; no default password or credential is committed. Use a trusted local interface and configure TLS before exposing a node beyond a trusted network.

## Static demonstration

The frontend can run in an explicitly labeled demonstration mode without a backend. It uses isolated data under `frontend/src/demo` and never presents demo actions as real operations. The GitHub Pages workflow is in `.github/workflows/pages-demo.yml`; the complete local node remains independent of GitHub Pages.

Demo: https://allyxzs.github.io/airbridge/

## Project map

```text
AirBridge-v2.0.0/
├── backend/          Go API, persistence, auth, storage, sync and node records
├── frontend/         React + TypeScript + Vite PWA
├── docs/             Operations and offline behavior notes
├── examples/         Docker Compose one-node and three-node layouts
├── scripts/           Standard-library packaging and backup helpers
├── assets/            Logo, banner and diagrams
├── .github/workflows/ CI, security and static demonstration workflows
├── openapi.yaml
├── ARCHITECTURE.md
├── SECURITY.md
├── CHANGELOG.md
└── DELIVERY_REPORT.md
```

## API and operations

The API is documented in `openapi.yaml`. `GET /healthz`, `GET /readyz` and `GET /metrics` are available for local orchestration. Content downloads support HTTP ranges. `GET /api/v1/ws` streams node and sync events to the dashboard. SQLite and content files live under the configured data directory and can be backed up with `scripts/backup.sh`.

## Requirements and limitations

A modest Linux host, Go 1.22 and a current Node.js toolchain are suitable for development. Runtime dependencies are intentionally small. Service workers require HTTPS or localhost in browsers. Offline external internet and local node availability are separate states: the PWA can show cached screens while the local API is unavailable, but it cannot fabricate real node metrics.

The full libp2p secure transport, OS-level gateway shaping, complete community moderation/messaging domain and authored Playwright execution remain follow-up work. See `DELIVERY_REPORT.md` for the exact implementation boundary.

## License and safety

MIT licensed. AirBridge is not an emergency, medical or official weather system. Only share content and connectivity that the community is authorized to distribute. See `SECURITY.md`.

## Development status

AirBridge v2.0.0 is an experimental development preview.

- Backend and frontend compilation have not yet been validated.
- Automated tests have not yet been executed.
- Active peer-to-peer synchronization is incomplete.
- libp2p and automatic node discovery are not implemented.
- GitHub Pages hosts demonstration mode only.
- The backend and frontend require separate serving configuration.
- A comprehensive security audit is still pending.

Not recommended for production or critical infrastructure.
