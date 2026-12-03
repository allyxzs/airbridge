# AirBridge v9 to v9.5

AirBridge v9.5.0 corrects backend API test setup and request decoding, and returns HTTP 413 for uploads that exceed the configured request limit. No database migration is required. Keep the existing `/data` volume when replacing a container.

The service worker cache namespace is now `airbridge-shell-v9.5`, so browsers fetch the updated shell after deployment.
