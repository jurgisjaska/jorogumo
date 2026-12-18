# Agents

## Project Context
- **Language**: Go 1.27+ (`go.mod` specifies `go 1.27.4`, module `github.com/jurgisjaska/jorogumo`). Write all services, tools, dashboard templates, and edge node code in Go unless there is no other option (e.g., native Android shell or minimal browser HTML/CSS/JS).
- **Framework**: Labstack Echo v5 (`github.com/labstack/echo/v5`, `github.com/labstack/echo-jwt/v5`)
- **Primary database**: MariaDB 12.3 (`mariadb:12.3` in `docker-compose.yaml`) via `jmoiron/sqlx` and `go-sql-driver/mysql`
- **Auth & Validation**: JWT (`golang-jwt/jwt/v5`), bcrypt (`golang.org/x/crypto`), `go-playground/validator/v10`
- **Mail**: Mailpit (`axllent/mailpit:v1.34` local SMTP) via `gopkg.in/gomail.v2`
- **Testing**: Standard `testing` package with `github.com/stretchr/testify`

## Project Structure
- `bin/`: Compiled service binaries (gitignored except `.gitignore`)
- `clients/android/`: Phase 1 Android phone kiosk docs and future thin native wrapper (if needed)
- `cmd/jorogumo/`: Core Brain HTTP service, API, embedded Admin Dashboard (`/admin`), and Device Face UI (`/device`)
- `cmd/node/`: Edge hardware/companion node CLI (desktop companion & Raspberry Pi ARM64 target)
- `database/`: MariaDB SQL schema (`schema.sql`) and Stargate SG-1 themed fixtures (`fixtures.sql`)
- `documentation/`: System architecture (`architecture.md`), API handler (`handlers.md`), and repository (`repositories.md`) conventions
- `hardware/raspberry-pi/`: Phase 2 Raspberry Pi wiring, motion, and deployment notes
- `internal/`: Core application packages:
  - `config.go`, `database.go`, `mail.go`: `.env` config loading (`godotenv`), MariaDB connection (`sqlx`), SMTP dialer (`gomail`)
  - `ai/`: LLM `Provider` interface and `MockProvider`
  - `api/`: Pagination/sorting request parsing, standard JSON envelopes, custom HTTP error handler, validator, JWT helpers (`api/token/`)
  - `assistant/`: Core character `Engine` orchestrating prompts, AI provider, computer tools, and hardware state
  - `database/`: Entity models and MariaDB repositories (`user/`, `character/`, `prompt/`, `device/`, `setting/`)
  - `handlers/`: Root status (`status.go`), `auth/`, `public/`, embedded Go `admin/` dashboard & `/device` kiosk UI, and JWT-protected `/v1/*` handlers
  - `hardware/`: Hardware/robot `Controller` interface (`SetExpression`, `Move`, `Speak`) and `MockController`
  - `runtime/`: Thread-safe live configuration, device heartbeat registry, and interaction telemetry store
  - `tools/`: Computer-interaction `Tool` interface, `Registry`, and built-in host tools
- `var/`: Runtime generated data such as logs (`var/logs/`), Docker volumes (`var/volumes/`), and temporary agent scripts (`var/scripts/`)

## Application Architecture
- Core server entrypoint in `cmd/jorogumo/main.go`, listening on `SERVICE_PORT` (default `8101`) loaded from `.env` via `internal.CreateConfig()`.
- If MariaDB is unreachable during early local development, `cmd/jorogumo` logs a warning and continues with in-memory `runtime.State` so the admin dashboard and device UI remain usable immediately.
- Echo middleware stack: `RequestLogger`, `Recover`, `CORS` (currently permissive for local LAN development; tighten before production), `api.CustomHTTPErrorHandler`, and `api.Validator`.
- Route groups:
  - `GET /status` — root status endpoint
  - `GET /admin`, `GET /admin/snapshot`, `POST /admin/config`, `POST /admin/chat`, `POST /admin/expression`, `POST /admin/heartbeat` — embedded Go `html/template` admin dashboard & hot-reload endpoints
  - `GET /device` — fullscreen expressive character face UI for the old Android phone
  - `/auth/*` — authentication handler scaffold
  - `/public/*` — unauthenticated route group
  - `/v1/*` — JWT-protected API (`/v1/status`, `/v1/assistant/chat`, `/v1/assistant/state`, `/v1/config`, `/v1/devices`, `/v1/devices/heartbeat`, `/v1/devices/expression`)

## Development Workflow
- Run commands from the repository root.
- **Linting & Formatting**: Always run `go fmt ./...` before handoff or committing.
- **Dependencies**: Use `go mod tidy` after adding or removing imports.
- **Testing**:
  - Full test suite with coverage: `make test`
  - Package-focused tests: `go test -v ./internal/<package>/...`
  - Prefer table-driven tests.
- **Make targets**:
  - `make build` / `make build-node` / `make build-rpi` / `make build-all`
  - `make run` / `make run-node`
  - `make test` / `make fmt`
  - `make up` / `make down` / `make kill` / `make network` / `make setup`
  - `make schema` (**destructive**) / `make fixtures`

## Git, Branching & Commits
- **Branching**: Branch off an up-to-date `main` for new work; do not commit directly to `main` unless explicitly requested. Use `feature/`, `fix/`, `refactor/`, `chore/` prefixes.
- **Commit Messages**: Present-tense leading verb (`Adds`, `Updates`, `Fixes`, `Integrates`, `Refactors`, `Removes`), concise subject line (<= 72 chars), atomic commits.
- **Guardrails**: Run `go fmt ./...`, `go mod tidy`, and relevant tests before committing. Never commit `.env`, `coverage.out`, compiled binaries in `bin/`, or local files under `var/`. Never commit or push automatically unless explicitly requested.

## Coding Standards
- **Naming**: `camelCase` for internal, `PascalCase` for exported, standard Go acronym rules (`UUID`, `ID`, `URL`, `JSON`, `API`, `HTTP`). Use `CreateXxx` for constructors.
- **Repositories**: Follow `documentation/repositories.md` (`Find`, `FindBy*`, `FindManyBy*`, `Save`, `Create`, `Update`, `Repository` struct, `*Repository` interface).
- **REST API Handlers**: Follow `documentation/handlers.md` (`index`, `show`, `create`, `update`, `destroy`), `api.CreateRequest(c)`, `api.Success` / `api.Error` / `api.Errors`, and `snake_case` JSON payloads.
- **Database**: Keep `-- sqlfluff dialect: mariadb` at the top of SQL files in `database/`. Use plural table names, UUID PKs, `snake_case` columns, and `created_at`, `updated_at`, `deleted_at` timestamps.

## Agent Instructions
- Always reuse or update existing functions, methods, and types when possible instead of creating duplicate variants.
- Place tests in `_test.go` files in the same package.
- Always use Go when writing helper scripts for agents.
- When generating fixtures and other demo data, always use the Stargate SG-1 theme.
- All binary files MUST always be output to the `bin/` directory.
- All temporary scripts generated by AI MUST be placed in `var/scripts/` (create on demand and do not commit).
- Do not run destructive database commands (`make schema`) or privileged host modifications (`make setup` using `sudo`) unless explicitly requested.
