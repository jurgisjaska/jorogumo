# Jorogumo

Go monorepo for **Jorogumo**, an AI character assistant designed to answer questions, interact with your computer, run on an Android phone or Raspberry Pi robot, and be configured live from an embedded admin dashboard.

## Monorepo Layout

```text
├── bin/                   # Compiled binaries (gitignored except .gitignore)
├── clients/android/       # Android kiosk setup & native wrapper notes
├── cmd/
│   ├── jorogumo/          # Core Brain API, Admin Dashboard, and Device Face UI
│   └── node/              # Edge / Raspberry Pi / Desktop companion node CLI
├── database/              # MariaDB schema (schema.sql) and fixtures (fixtures.sql)
├── documentation/         # Architecture, REST handler, and repository conventions
├── hardware/raspberry-pi/ # Raspberry Pi hardware & ARM64 cross-compile notes
├── internal/
│   ├── ai/                # LLM provider interface + local MockProvider
│   ├── api/               # Standard envelopes, error handler, validator, JWT helpers
│   ├── assistant/         # Character engine (prompting, tool loop, hardware sync)
│   ├── database/          # MariaDB repositories (user, character, prompt, device, setting)
│   ├── handlers/          # HTTP handlers (status, auth, public, admin/device UI, v1 API)
│   ├── hardware/          # Device & robot actuator/display/audio abstraction layer
│   ├── runtime/           # Thread-safe live config, devices, and telemetry
│   └── tools/             # Computer-interaction tool registry + starter host tools
└── var/                   # Runtime logs and Docker volumes
```

## Quick Start

### Run Locally (In-Memory Dev Mode)

Start the service without Docker or external AI keys (uses the local `mock` AI provider and falls back to in-memory state if MariaDB is unavailable):

```shell
cp .env.example .env
make run
```

Endpoints:
- **Admin Dashboard**: [http://localhost:8101/admin](http://localhost:8101/admin)
- **Device Face UI**: [http://localhost:8101/device](http://localhost:8101/device)
- **API Status**: [http://localhost:8101/status](http://localhost:8101/status)

### Full Stack with MariaDB & Mailpit

```shell
make setup
make up
make schema
make fixtures
make run
```

### Edge / Raspberry Pi Node

Run locally:

```shell
make run-node
```

Cross-compile for 64-bit Raspberry Pi (`linux/arm64`):

```shell
make build-rpi
```

All binaries are written to `./bin/`.

### Testing & Formatting

```shell
make fmt
make test
```
