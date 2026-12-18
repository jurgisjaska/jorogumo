# Jorogumo

A Go-first monorepo for **Jorogumo**, a physically embodied AI character companion inspired by Rocky (from *Project Hail Mary*) — designed to answer questions, interact with your computer via tools, run first on an old Android phone, and evolve into a moving Raspberry Pi robot.

Built on top of [`jurgisjaska/golang-template`](https://github.com/jurgisjaska/golang-template) (Go 1.27+, Labstack Echo v5, MariaDB + `sqlx`, JWT, and `validator/v10`), with a pure-Go embedded Admin Dashboard and Android Device Face UI.

## Monorepo Layout

```text
├── bin/                   # Compiled binaries (gitignored except .gitignore)
├── clients/android/       # Phase 1: Android kiosk setup & future native wrapper notes
├── cmd/
│   ├── jorogumo/          # Core Brain API + embedded Admin Dashboard + Android Face UI
│   └── node/              # Edge / Raspberry Pi / Desktop companion node CLI
├── database/              # MariaDB schema (schema.sql) and Stargate SG-1 fixtures (fixtures.sql)
├── documentation/         # Architecture, REST handler, and repository conventions
├── hardware/raspberry-pi/ # Phase 2: Raspberry Pi robot hardware & ARM64 cross-compile notes
├── internal/
│   ├── ai/                # LLM provider interface + deterministic local MockProvider
│   ├── api/               # Standard envelopes, error handler, validator, JWT helpers
│   ├── assistant/         # Character orchestration engine (prompting + tool loop + hardware sync)
│   ├── database/          # MariaDB repositories (user, character, prompt, device, setting)
│   ├── handlers/          # HTTP handlers (status, auth, public, admin/device UI, v1 API)
│   ├── hardware/          # Device & robot actuator/display/audio abstraction layer
│   ├── runtime/           # Thread-safe live hot-reloadable config, devices, and telemetry
│   └── tools/             # Computer-interaction tool registry + starter host tools
└── var/                   # Runtime logs and Docker volumes
```

## Quick Start

### 1. Run Immediately (In-Memory Dev Mode)

You can start the Jorogumo brain right away without Docker or external AI keys (it boots with the local `mock` AI provider and falls back to in-memory runtime state if MariaDB is not running yet):

```shell
cp .env.example .env
make run
```

Then open:
- **Admin Dashboard**: [http://localhost:8101/admin](http://localhost:8101/admin) — edit character name, persona, system prompt, temperature, and trigger expressions on the fly.
- **Android Phone Face UI**: [http://localhost:8101/device](http://localhost:8101/device) — open this URL on your old Android phone on the same Wi-Fi network.
- **API Status**: [http://localhost:8101/status](http://localhost:8101/status)

### 2. Full Stack with MariaDB & Mailpit

```shell
make setup
make up
make schema
make fixtures
make run
```

### 3. Run or Cross-Compile an Edge / Raspberry Pi Node

Run locally on your computer:

```shell
make run-node
```

Cross-compile for a 64-bit Raspberry Pi (`linux/arm64`):

```shell
make build-rpi
```

All binaries are written to `./bin/`.

### 4. Testing & Formatting

```shell
make fmt
make test
```

## Roadmap

- **Phase 1 (Android Phone Companion)**: Connect an old Android phone via `/device` (or a thin Android WebView/voice shell in `clients/android/`), wire up a real LLM provider (`internal/ai/`), add voice STT/TTS, and expand computer-interaction tools (`internal/tools/`).
- **Phase 2 (Raspberry Pi Robot)**: Cross-compile `cmd/node` for `linux/arm64`, implement a GPIO/PWM servo driver behind `internal/hardware.Controller`, and map character moods/tool events to physical gestures.
