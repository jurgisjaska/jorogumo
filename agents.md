# Agents

## Project Context
- **Language**: Go 1.27+ (`go.mod` specifies `go 1.27.4`, module `github.com/jurgisjaska/jorogumo`). Write all services, tools, dashboard templates, and edge node code in Go unless there is no other option (e.g., native Android shell or minimal browser HTML/CSS/JS).
- **Framework**: Labstack Echo v5 (`github.com/labstack/echo/v5`, `github.com/labstack/echo-jwt/v5`)
- **Primary database**: MariaDB 12.3 (`mariadb:12.3` in `docker-compose.yaml`) via `jmoiron/sqlx` and `go-sql-driver/mysql`
- **Auth & Validation**: JWT (`golang-jwt/jwt/v5`), bcrypt (`golang.org/x/crypto`), `go-playground/validator/v10`
- **Testing**: Standard `testing` package with `github.com/stretchr/testify`

## Project Structure
- `bin/`: Compiled service binaries (gitignored except `.gitignore`)
- `clients/admin/`: Vue 3 (Composition API) + Tabler.io Admin SPA talking to the Brain HTTP/JSON & SSE API
- `clients/android/`: Android phone kiosk docs and native WebView/TTS/STT wrapper
- `cmd/jorogumo/`: Core Brain HTTP/JSON & SSE API service and embedded Device Face UI (`/device`)
- `cmd/node/`: Edge hardware/companion node CLI (desktop companion & Raspberry Pi ARM64 target)
- `database/`: MariaDB SQL schema (`schema.sql`) and starter fixtures (`fixtures.sql`)
- `documentation/`: System architecture (`architecture.md`), API handler (`handlers.md`), and repository (`repositories.md`) conventions
- `hardware/raspberry-pi/`: Raspberry Pi wiring, motion, and deployment notes
- `internal/`: Core application packages:
  - `config.go`, `database.go`: `.env` config loading (`godotenv`) and MariaDB connection (`sqlx`)
  - `ai/`: LLM `Provider` interface and `MockProvider`
  - `api/`: Pagination/sorting request parsing, standard JSON envelopes, custom HTTP error handler, validator, JWT helpers (`api/token/`)
  - `assistant/`: Core character `Engine` orchestrating prompts, AI provider, computer tools, emotion detection, and hardware state
  - `characters/`: Character library service coordinating `runtime.State` with optional MariaDB persistence (`Rocky`, `TARS`, `J.A.R.V.I.S.` starter roster)
  - `commands/`: Instant pre-LLM voice/text command `Registry` (built-in `stop_conversation`, `play_demo`, `switch_character` + custom `speak`/`set_expression`/`run_tool` commands)
  - `database/`: Entity models and MariaDB repositories (`user/`, `character/`, `prompt/`, `device/`, `conversation/`, `message/`, `speech/`, `tool/`, `command/`, `setting/`)
  - `emotion/`: Local ONNX emotion classifier (`hugot`) with heuristic fallback and multi-sentence segmenter
  - `handlers/`: Root status (`status.go`), `auth/`, `public/`, `admin/` JSON/SSE API & embedded `/device` kiosk UI, and JWT-protected `/v1/*` handlers
  - `hardware/`: Hardware/robot `Controller` interface (`SetExpression`, `Move`, `Speak`) and `MockController`
  - `runtime/`: Thread-safe live configuration, character library, device heartbeat/voice registry, and interaction telemetry store
  - `tools/`: Computer-interaction `Tool` interface, `Registry`, and built-in host tools
  - `tts/`: Local Apple Silicon `mlx-audio` process supervisor (auto-starts/stops with Brain) + OpenAI-compatible neural TTS & zero-shot voice cloning client (Kokoro + Chatterbox-Turbo/Qwen3-TTS), local voice clip store (`var/voices/`), bounded WAV clip cache, and pure-Go audio FX DSP (`rocky` musical chords/resonance, `tars` tactical radio, `jarvis` holographic reverb)
- `var/`: Runtime generated data such as logs (`var/logs/`), Docker volumes (`var/volumes/`), and temporary agent scripts (`var/scripts/`)

## Application Architecture
- Core server entrypoint in `cmd/jorogumo/main.go`, listening on `SERVICE_PORT` (default `8201`) loaded from `.env` via `internal.CreateConfig()`. The Vue 3 Admin SPA (`clients/admin/`) runs on port `8202` (`make run-admin`) and proxies API calls to `http://localhost:8201`.
- If MariaDB is unreachable during early local development, `cmd/jorogumo` logs a warning and continues with in-memory `runtime.State` so the admin dashboard and device UI remain usable immediately.
- Echo middleware stack: `RequestLogger`, `Recover`, `CORS` (currently permissive for local LAN development; tighten before production), `api.CustomHTTPErrorHandler`, and `api.Validator`.
- Only one character from the library is active at a time; selecting or editing characters in the Admin SPA (`clients/admin/`) applies live across all connected devices via SSE.
- Route groups:
  - `GET /status` — root status endpoint
  - `GET /admin/snapshot`, `GET /admin/expressions`, `GET /admin/events`, `POST /admin/config`, `/admin/characters*` (CRUD, `/activate`, `/duplicate`, `/preview`), `GET /admin/tts/status`, `GET /admin/tts/audio/:id`, `POST /admin/tts/preview`, `/admin/tts/samples*` (list, upload, play, delete reference clips), `POST /admin/chat`, `POST /admin/speak`, `POST /admin/speak/stop`, `POST /admin/expression`, `POST /admin/heartbeat` — JSON/SSE admin API consumed by `clients/admin/`
  - `GET /device` — fullscreen expressive character face UI for the Android phone (`?kiosk=1`) and browser device view
  - `/auth/*` — authentication handler scaffold
  - `/public/*` — unauthenticated route group
  - `/v1/*` — JWT-protected API (`/v1/status`, `/v1/assistant/chat`, `/v1/assistant/state`, `/v1/config`, `/v1/characters*`, `/v1/devices`, `/v1/devices/heartbeat`, `/v1/devices/expression`, `/v1/devices/speak`, `/v1/devices/speak/stop`)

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
  - `make install-admin` / `make run-admin` / `make build-admin`
  - `make install-tts` / `make run-tts`
  - `make test` / `make fmt`
  - `make up` / `make up-tts` / `make down` / `make kill` / `make network` / `make setup`
  - `make schema` (**destructive**) / `make fixtures`

## Git, Branching & Commits
- **Branching**: Branch off an up-to-date `main` for new work; do not commit directly to `main` unless explicitly requested. Use `feature/`, `fix/`, `refactor/`, `chore/` prefixes.
- **Commit Messages**: Present-tense leading verb (`Adds`, `Updates`, `Fixes`, `Integrates`, `Refactors`, `Removes`), concise subject line (<= 72 chars), atomic commits.
- **Guardrails**: Run `go fmt ./...`, `go mod tidy`, and relevant tests before committing. Never commit `.env`, `coverage.out`, compiled binaries in `bin/`, or local files under `var/`. Never commit or push automatically unless explicitly requested.

## Coding Standards
- **Naming**: `camelCase` for internal, `PascalCase` for exported, standard Go acronym rules (`UUID`, `ID`, `URL`, `JSON`, `API`, `HTTP`). Use `CreateXxx` for constructors.
- **Repositories**: Follow `documentation/repositories.md` (`Find`, `FindBy*`, `FindManyBy*`, `Save`, `Create`, `Update`, `Repository` struct, `*Repository` interface).
- **REST API Handlers**: Follow `documentation/handlers.md` (`index`, `show`, `create`, `update`, `destroy`), `api.CreateRequest(c)`, `api.Success` / `api.Error` / `api.Errors`, and `snake_case` JSON payloads.
- **Database**: Keep `-- sqlfluff dialect: mariadb` at the top of SQL files in `database/`. Use plural table names, `INT UNSIGNED AUTO_INCREMENT` PKs, `snake_case` columns, and `created_at`, `updated_at`, `deleted_at` timestamps.

## Agent Instructions
- Always reuse or update existing functions, methods, and types when possible instead of creating duplicate variants.
- Place tests in `_test.go` files in the same package.
- Always use Go when writing helper scripts for agents.
- All binary files MUST always be output to the `bin/` directory.
- All temporary scripts generated by AI MUST be placed in `var/scripts/` (create on demand and do not commit).
- Do not start, stop, or restart the Jorogumo Brain (`make run`, `cmd/jorogumo`) automatically — the maintainer starts, stops, and restarts the Brain manually in their terminal after changes (only manage the Brain process if explicitly requested).
- Whenever changes are made to the Android kiosk app (`clients/android/`), automatically rebuild the debug APK (`cd clients/android && JAVA_HOME=/opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home ./gradlew assembleDebug`) and deploy/relaunch it on the connected Android device (`android run --apks=clients/android/app/build/outputs/apk/debug/app-debug.apk --activity=com.jurgisjaska.jorogumo.MainActivity`).
- Do not run destructive database commands (`make schema`) or privileged host modifications (`make setup` using `sudo`) unless explicitly requested.
