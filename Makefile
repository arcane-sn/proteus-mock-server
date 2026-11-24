.PHONY: build run test

build:
	cd apps/server && go build -o ../../bin/server ./cmd/server

run:
	cd apps/server && go run ./cmd/server

test:
	cd apps/server && go test ./...
