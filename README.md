# Proteus Mock Server

A mock server written in Go with [Chi](https://github.com/go-chi/chi).

> **Status: early scaffold.** The server loads its configuration and serves a health check. Creating mocks, the dashboard and MCP support are not implemented yet.

## Quick start

Requires Go 1.22 or newer.

```sh
JWT_SECRET=dev-only-secret make run
```

Then, in another terminal:

```sh
curl -i localhost:8080/healthz   # 200, body: ok
```

If port 8080 is already in use, pick another one with `PORT=8099`.

## API

| Method | Path       | Response                |
|--------|------------|-------------------------|
| `GET`  | `/healthz` | `200`, plain text `ok`  |

## Configuration

| Variable      | Required | Default             | Description                    |
|---------------|----------|---------------------|--------------------------------|
| `JWT_SECRET`  | yes      | -                   | Secret for signing JWTs        |
| `PORT`        | no       | `8080`              | HTTP port (1-65535)            |
| `DB_PATH`     | no       | `./data/proteus.db` | SQLite database path           |
| `SIGNUP_MODE` | no       | `open`              | `open` or `closed`             |

The server exits with an error and a non-zero code if `JWT_SECRET` is missing or a value is invalid.

`JWT_SECRET`, `DB_PATH` and `SIGNUP_MODE` are loaded and checked, but no feature uses them yet.

## Development

| Command      | What it does                                   |
|--------------|------------------------------------------------|
| `make run`   | Runs the server, with env vars from your shell |
| `make build` | Builds the binary to `bin/server`              |
| `make test`  | Runs all Go tests in `apps/server`             |

## Project layout

```
apps/
  server/
    cmd/server/        entry point and graceful shutdown
    internal/config/   environment loading and validation
    internal/health/   /healthz
  dashboard/           placeholder
docs/                  placeholder
```
