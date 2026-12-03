# AirBridge v8 to v9

AirBridge v9.0.0 fixes queue and storage test failures and updates Gorilla WebSocket to a version marked fixed for GO-2026-6278. No database migration is required. Keep the existing `/data` volume when replacing a container.

The service worker uses the `airbridge-shell-v9` cache namespace so clients fetch the updated app shell.
