# Proteus Mock Server

## Environment variables

| Variable      | Required | Default             | Description                    |
|---------------|----------|---------------------|--------------------------------|
| `JWT_SECRET`  | yes      | -                   | Secret for signing JWTs        |
| `PORT`        | no       | `8080`              | HTTP port (1-65535)            |
| `DB_PATH`     | no       | `./data/proteus.db` | SQLite database path           |
| `SIGNUP_MODE` | no       | `open`              | `open` or `closed`             |

The server exits with an error and a non-zero code if `JWT_SECRET` is missing or a value is invalid.

## Make targets

- `make build`: builds the binary to `bin/server`.
- `make run`: runs the server; env vars are passed from the shell, e.g. `JWT_SECRET=x make run`.
- `make test`: runs all Go tests in `apps/server`.

Check that the server is up: `curl localhost:8080/healthz` returns `200` with body `ok`.
