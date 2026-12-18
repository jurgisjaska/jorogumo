# Jorogumo

Go monorepo for **Jorogumo**, an expressive AI character assistant designed to answer questions, interact with your computer, switch between characters and voices from a web Admin SPA, and run on an Android phone or Raspberry Pi robot.

## Monorepo Layout

```text
├── bin/                   # Compiled binaries (gitignored except .gitignore)
├── clients/
│   ├── admin/             # Vue 3 + Tabler.io Admin SPA (Control, Character Library, Devices)
│   └── android/           # Native Android fullscreen face kiosk with TTS/STT bridges
├── cmd/
│   ├── jorogumo/          # Core Brain HTTP/JSON & SSE API and embedded Device Face UI
│   └── node/              # Edge / Raspberry Pi / Desktop companion node CLI
├── database/              # MariaDB schema (schema.sql) and starter fixtures (fixtures.sql)
├── documentation/         # Architecture, REST handler, and repository conventions
├── hardware/raspberry-pi/ # Raspberry Pi hardware & ARM64 cross-compile notes
├── internal/
│   ├── ai/                # LLM provider interface + local MockProvider
│   ├── api/               # Standard envelopes, error handler, validator, JWT helpers
│   ├── assistant/         # Character engine (prompting, tool loop, emotion sync, hardware sync)
│   ├── characters/        # Character library service (Rocky, TARS, J.A.R.V.I.S. + CRUD/persistence)
│   ├── database/          # MariaDB repositories (user, character, prompt, device, setting)
│   ├── emotion/           # Local ONNX emotion detection + heuristic fallback & segmenter
│   ├── handlers/          # HTTP handlers (status, auth, public, admin API + /device UI, v1 API)
│   ├── hardware/          # Device & robot actuator/display/audio abstraction layer
│   ├── runtime/           # Thread-safe live config, character library, devices, and telemetry
│   ├── tools/             # Computer-interaction tool registry + starter host tools
│   └── tts/               # Local mlx-audio supervisor, voice cloning, clip cache & WAV FX DSP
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
- **Admin Dashboard (Vue 3 SPA via `make run-admin`)**: [http://localhost:8202](http://localhost:8202)
- **Device Face UI (Brain)**: [http://localhost:8201/device](http://localhost:8201/device)
- **API Status (Brain)**: [http://localhost:8201/status](http://localhost:8201/status)

### Local Apple Silicon Neural TTS & Voice Cloning (`mlx-audio`)

On Apple Silicon Macs, Jorogumo uses **`mlx-audio`** locally (100% free, offline, Metal GPU accelerated) and **automatically starts and stops it with the Brain** (`make run`):

- **Preset multi-character voices**: `mlx-community/Kokoro-82M-bf16` (supports multi-voice blending + Brain WAV FX DSP such as Rocky's musical chords, TARS's tactical intercom EQ, and J.A.R.V.I.S.'s holographic sheen).
- **Zero-shot voice cloning**: `mlx-community/chatterbox-turbo-fp16` — upload a clean 6–15 second reference clip (`.wav`, `.mp3`, `.m4a`, etc.) in the Admin SPA **Character Library** (stored in `var/voices/`) and assign it to any character.
- **Zero background usage when stopped**: when you exit the Brain (`Ctrl+C`), the Brain automatically terminates its managed `mlx-audio` subprocess so no RAM or GPU stays occupied.

One-time setup on Apple Silicon:

```shell
make install-tts
make run
```

You can also run the Docker Kokoro CPU container side-by-side (`make up-tts`, port `8880`) while `mlx-audio` runs on port `8890`, and pick **MLX-Audio**, **Kokoro (Docker)**, or **On-Device** independently per character in the Admin SPA. Characters automatically fall back to on-device TTS if their selected backend is offline.

### Full Stack with MariaDB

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
