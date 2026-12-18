# Jorogumo Architecture

Jorogumo is organized as a single Go monorepo split into a **Brain** (`cmd/jorogumo`), **Edge / Hardware Nodes** (`cmd/node`), a **Vue 3 Admin SPA** (`clients/admin`), and a native **Android Face Kiosk** (`clients/android`) backed by the embedded `/device` UI.

## System Overview

```text
+---------------------------+     HTTP / JSON / SSE      +------------------------------------+
|  Admin SPA                | <------------------------> |                                    |
|  (clients/admin, :8202)   |   Character library,       |      Jorogumo Brain (:8201)        |
+---------------------------+   speech, expressions,     |      (cmd/jorogumo)                |
                                live telemetry           |                                    |
+---------------------------+     HTTP / JSON / SSE      |  - internal/runtime (State)        |
|  Android / Browser Device | <------------------------> |  - internal/characters (Library)   |
|  (/device & ?kiosk=1)     |   Face state, TTS/STT,     |  - internal/assistant (Engine)     |
+---------------------------+   audio clips & voices     |  - internal/emotion (Detector)     |
                                                         |  - internal/tts (MLX-Audio + FX)   |
+---------------------------+     HTTP / JSON            |  - internal/ai (Providers)         |
|  Raspberry Pi / Desktop   | <------------------------> |  - internal/tools (Host tools)     |
|  (cmd/node, linux/arm64)  |   Heartbeats, motion,      |  - internal/database (MariaDB)     |
+---------------------------+   sensors, local tools     +------------------------------------+
```

## Core Design Principles

1. **Go-First**: Both the server (`cmd/jorogumo`) and edge daemon (`cmd/node`) share Go packages (`internal/hardware`, `internal/runtime`, `internal/tools`), and the `/device` face UI is embedded directly into the Go binary via `//go:embed`.
2. **Single Active Character Across All Devices**: `internal/characters.Service` and `internal/runtime.State` manage the character library (seeded with Rocky, TARS, and J.A.R.V.I.S., persisted to MariaDB when connected, with in-memory fallback). Selecting or updating the active character in the Admin SPA immediately updates its personality, prompts, expression, and voice profile (either local Brain-managed `mlx-audio` neural TTS / zero-shot voice cloning + WAV FX DSP, Kokoro Docker, or on-device TTS) across all connected devices over SSE.
3. **Hardware Abstraction**: `internal/hardware.Controller` defines `SetExpression`, `Move`, and `Speak`. `MockController` tracks expressions and utterances for screen-only devices, while a GPIO/PWM servo driver can implement the same interface on Raspberry Pi.
4. **Tool-Driven Computer Interaction**: Computer control capabilities live behind `internal/tools.Tool` in `internal/tools.Registry` so host actions stay explicit and testable.
