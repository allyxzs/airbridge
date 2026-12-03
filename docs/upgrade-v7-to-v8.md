# AirBridge v7 to v8

AirBridge v8.0.0 fixes backend compile blockers in configuration typing, Ed25519 verification and HTTP request decoding. No database migration is required. Keep the existing `/data` volume when replacing a container.

The service worker uses the `airbridge-shell-v8` cache namespace so browsers fetch the updated application shell. The frontend dependency lock remains in place for reproducible CI and container builds.
