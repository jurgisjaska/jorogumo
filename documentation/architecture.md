# Jorogumo Architecture

Jorogumo is organized as a single Go monorepo split into a **Brain** (`cmd/jorogumo`) and **Edge / Hardware Nodes** (`cmd/node`), with embedded UIs for the Admin Dashboard and device face display.

## System Overview

```text
+---------------------------+        HTTP / JSON         +--------------------------------+
|  Admin Dashboard (/admin) | <------------------------> |                                |
|  (Go html/template)       |   Hot-reload prompts,      |      Jorogumo Brain            |
+---------------------------+   monitor telemetry        |      (cmd/jorogumo)            |
                                                         |                                |
+---------------------------+        HTTP / JSON         |  - internal/runtime (State)    |
|  Android Phone            | <------------------------> |  - internal/assistant (Engine) |
|  (/device kiosk UI)       |   Face state + chat        |  - internal/ai (Providers)     |
+---------------------------+                            |  - internal/tools (Host tools) |
                                                         |  - internal/database (MariaDB) |
+---------------------------+        HTTP / JSON         |                                |
|  Raspberry Pi / Desktop   | <------------------------> |                                |
|  (cmd/node, linux/arm64)  |   Heartbeats, motion,      +--------------------------------+
+---------------------------+   sensors, local tools
```

## Core Design Principles

1. **Go-First**: Both the server (`cmd/jorogumo`) and edge daemon (`cmd/node`) share Go packages (`internal/hardware`, `internal/runtime`, `internal/tools`), and the admin/device UIs are embedded directly into the Go binary via `//go:embed`.
2. **Hot-Reloadable Config**: `internal/runtime.State` keeps the active character name, persona, system prompt, prompt snippets, model, and temperature in a thread-safe store so updates from `/admin` or `PUT /v1/config` take effect immediately.
3. **Hardware Abstraction**: `internal/hardware.Controller` defines `SetExpression`, `Move`, and `Speak`. `MockController` tracks expressions and utterances for screen-only devices, while a GPIO/PWM servo driver can implement the same interface on Raspberry Pi.
4. **Tool-Driven Computer Interaction**: Computer control capabilities live behind `internal/tools.Tool` in `internal/tools.Registry` so host actions stay explicit and testable.
