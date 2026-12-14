# AirBridge — verificação local completa.
.PHONY: verify backend frontend

verify: backend frontend

backend:
	cd backend && test -z "$$(gofmt -l .)" && go vet ./... && go test ./... -count=1

frontend:
	cd frontend && npm run typecheck && npm run build && npm run build:demo
