# Jorogumo Admin SPA

Vue 3 (Composition API) + [Tabler.io](https://tabler.io/) admin dashboard for controlling Jorogumo's live face, speech output, character/voice config, and connected devices via the Brain API.

## Development

1. Start the Jorogumo Brain in one terminal:
   ```sh
   make run
   ```
2. Install dependencies (first time only) and start the Vite dev server in another terminal:
   ```sh
   make install-admin
   make run-admin
   ```
3. Open `http://localhost:8202` locally, or `http://mini.lan:8202` from other devices on your LAN.

By default, Vite listens on all interfaces (`0.0.0.0:8202`), allows `mini.lan`, `*.lan`, and `*.local` hostnames (extendable via `VITE_ALLOWED_HOSTS`), and proxies `/admin/*`, `/status`, `/device`, and `/v1/*` to `http://127.0.0.1:8201`. Override `VITE_BRAIN_URL` (proxy target) or `VITE_API_BASE_URL` (direct API origin for production builds) if your Brain runs on another host/port.

## Production Build

```sh
make build-admin
```

Outputs static assets to `clients/admin/dist/`.
