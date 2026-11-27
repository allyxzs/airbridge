# Security model

AirBridge assumes a community-operated local network where every participating node must be explicitly approved. The system is not an anonymity network and must not be used to bypass provider controls, access credentials, or distribute material without authorization.

## Controls

User passwords are hashed with bcrypt. Sessions are random, server-side records with an expiry. Roles are `admin`, `operator`, `moderator`, `user` and `visitor`. Private API routes require a valid session and role checks. Uploads are bounded by configuration, stored outside the web root and addressed by SHA-256 rather than user-controlled paths. SQL uses parameterized queries. Responses include restrictive content security, frame and MIME-sniffing headers. A lightweight per-IP rate limiter protects authentication and upload endpoints.

Node-to-node operations require an approved node record and a node token. Tokens are generated locally and are never committed. Deployments that need transport-level encryption should place the node API behind TLS or use the planned libp2p secure transport adapter; plain HTTP should be restricted to a trusted local network during development.

## Threat model

Relevant threats include an unapproved device joining the community, private-file enumeration, path traversal, oversized uploads, replay of stale sync operations, session theft, malicious community content and denial of service. The baseline mitigates the first five at the application layer, but physical access to a node, compromised administrators, malicious files and hostile L2 networks remain outside the baseline guarantee.

## Privacy and retention

Only operational metadata needed for delivery, auditing and sync is retained. Administrators should configure backups and retention according to local policy. Do not place personal data, private keys, real passwords or tokens in source control.
