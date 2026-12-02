# AirBridge v6 to v7

AirBridge v7.0.0 fixes build blockers in the frontend and backend and restores live WebSocket broadcasts. No database schema migration is required. Keep the existing `/data` volume when replacing a container.

The service worker uses a new `airbridge-shell-v7` cache namespace, so clients will fetch the updated app shell after deployment. The frontend lockfile is now committed and is used by CI and Docker builds.
