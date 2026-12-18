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
3. Open `http://localhost:8202`.

By default, Vite proxies `/admin/*`, `/status`, `/device`, and `/v1/*` to `http://localhost:8201`. Override `VITE_BRAIN_URL` (proxy target) or `VITE_API_BASE_URL` (direct API origin for production builds) if your Brain runs on another host/port.

## Production Build

```sh
make build-admin
```

Outputs static assets to `clients/admin/dist/`.
