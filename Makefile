.PHONY: build run test dashboard dev-dashboard docker mcp

# Build the dashboard into apps/server/internal/web/dist (embedded by the Go binary).
dashboard:
	cd apps/dashboard && npm ci && npm run build
	touch apps/server/internal/web/dist/.gitkeep

# Single binary with the dashboard embedded.
build: dashboard
	cd apps/server && go build -o ../../bin/server ./cmd/server

run:
	cd apps/server && go run ./cmd/server

# Vite dev server with API proxy to a server on :8080.
dev-dashboard:
	cd apps/dashboard && npm run dev

test:
	cd apps/server && go test ./...

docker:
	docker build -t proteus-mock-server .

# MCP server for Claude Code (apps/mcp/dist/index.js).
mcp:
	cd apps/mcp && npm ci && npm run build
