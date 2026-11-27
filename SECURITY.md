# Security model

AirBridge assumes a community-operated local network where every participating node and user must be explicitly approved. It is not an anonymity system and must never be used to bypass provider controls, harvest credentials or distribute unauthorized material.

## Controls implemented in v3

Accounts: bcrypt password hashing, HttpOnly + SameSite=Lax session cookies (Secure when served over TLS), server-side session records with expiry and revocation on logout, five RBAC roles (admin, operator, moderator, user, visitor) enforced per route, and a transactional first-admin setup that cannot race.

Transport: strict CORS allow-list (no wildcard with credentials), CSP, nosniff, frame-deny and referrer headers on every response; WebSocket upgrades reject origins outside the allow-list.

Peers: Ed25519 challenge-response handshakes; peers must be registered with ID and public key on both sides; signatures and key equality verified per exchange; inbound connection limits; peer secrets are never stored (public keys only, with a SHA-256 fingerprint integrity record).

Inputs: parameterized SQL everywhere, JSON body limits, upload size caps enforced by `MaxBytesReader`, path validation against traversal, content addressing by SHA-256 (user input never touches filesystem paths), MIME tracking, resource-level authorization for private library items.

Abuse resistance: per-IP token buckets on login (burst 5, ~1/5s sustained) and uploads; bounded WebSocket read limits; SQLite single-writer pool to avoid concurrent-write failures.

Auditing: `audit_events` records logins, setups, moderation actions and node registrations without passwords or tokens.

## Threat model

Covered: unauthorized device joining (peer registration + signature checks), credential brute force (rate limits + bcrypt), session theft via script (HttpOnly cookies + CSP), SQL injection, path traversal, oversized uploads, replayed handshakes (nonces), XSS (no user HTML rendering; CSP), unauthorized private content reads (visibility + owner checks).

Outside the baseline: physical access to a node, compromised administrator machines, malicious file *contents* (antivirus/scan is follow-up), hostile L2 networks (deploy TLS via a reverse proxy for exposure beyond a trusted LAN), and traffic analysis.

## Secrets policy

No credentials, tokens or keys are committed. `.env.example` contains only public, clearly fictional defaults. Node private keys live in `<data>/node.key` (0600) and never leave the node. If a peer key is compromised, re-register the peer with a new key; rotate user sessions by revoking them (logout all / database purge).

## Reporting

Report vulnerabilities privately via the repository's security advisory feature rather than public issues.
