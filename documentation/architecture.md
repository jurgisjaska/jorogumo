# Jorogumo Architecture

Jorogumo is organized as a single Go monorepo split into a **Brain** (`cmd/jorogumo`) and **Edge / Hardware Nodes** (`cmd/node`), with thin client surfaces for the Admin Dashboard and Android phone display.

## High-Level System Flow

```text
+---------------------------+        HTTP / JSON         +--------------------------------+
|  Admin Dashboard (/admin) | <------------------------> |                                |
|  (Go html/template)       |   Hot-reload prompts,      |      Jorogumo Brain            |
+---------------------------+   monitor telemetry        |      (cmd/jorogumo)            |
                                                         |                                |
+---------------------------+        HTTP / JSON         |  - internal/runtime (State)    |
|  Phase 1: Android Phone   | <------------------------> |  - internal/assistant (Engine) |
|  (/device kiosk UI)       |   Face state + voice/chat  |  - internal/ai (Providers)     |
+---------------------------+                            |  - internal/tools (Host tools) |
                                                         |  - internal/database (MariaDB) |
+---------------------------+        HTTP / JSON         |                                |
|  Phase 2: Raspberry Pi    | <------------------------> |                                |
|  (cmd/node, linux/arm64)  |   Heartbeats, motion,      +--------------------------------+
+---------------------------+   sensors, local tools
```

## Core Design Principles

1. **Go-First Everywhere**: Both the server (`cmd/jorogumo`) and robot/companion daemon (`cmd/node`) share Go packages (`internal/hardware`, `internal/runtime`, `internal/tools`), and the admin/device UIs are embedded directly into the Go binary via `//go:embed`.
2. **Hot-Reloadable Character & Prompts**: `internal/runtime.State` keeps the active character name, persona, system prompt, modular prompt snippets, model, and temperature in a thread-safe live store so changes from `/admin` or `PUT /v1/config` take effect on the very next turn without restarting.
3. **Hardware Abstraction From Day 1**: `internal/hardware.Controller` defines `SetExpression`, `Move`, and `Speak`. During Phase 1 (Android phone), `MockController` tracks expressions and utterances while the phone renders the face. In Phase 2 (Raspberry Pi), a GPIO/PWM servo driver plugs into the exact same interface.
4. **Tool-Driven Computer Interaction**: Computer control capabilities live behind `internal/tools.Tool` in `internal/tools.Registry` so every host action is explicit, auditable, and testable.
