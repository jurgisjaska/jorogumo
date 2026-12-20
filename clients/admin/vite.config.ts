import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'

const DEFAULT_ALLOWED_HOSTS = ['mini.lan', '.mini.lan', '.lan', '.local']

function resolveAllowedHosts(raw?: string): true | string[] {
  const trimmed = (raw ?? '').trim()
  if (!trimmed) {
    return DEFAULT_ALLOWED_HOSTS
  }
  if (trimmed === '*' || trimmed.toLowerCase() === 'true' || trimmed.toLowerCase() === 'all') {
    return true
  }
  const extras = trimmed
    .split(',')
    .map((host) => host.trim())
    .filter(Boolean)
  return Array.from(new Set([...DEFAULT_ALLOWED_HOSTS, ...extras]))
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const brainTarget = env.VITE_BRAIN_URL || process.env.VITE_BRAIN_URL || 'http://127.0.0.1:8201'
  const allowedHosts = resolveAllowedHosts(env.VITE_ALLOWED_HOSTS || process.env.VITE_ALLOWED_HOSTS)

  const proxy = {
    '/admin': {
      target: brainTarget,
      changeOrigin: true,
    },
    '/status': {
      target: brainTarget,
      changeOrigin: true,
    },
    '/device': {
      target: brainTarget,
      changeOrigin: true,
    },
    '/v1': {
      target: brainTarget,
      changeOrigin: true,
    },
  }

  return {
    plugins: [vue()],
    server: {
      host: true,
      port: 8202,
      strictPort: true,
      allowedHosts,
      proxy,
    },
    preview: {
      host: true,
      port: 8202,
      strictPort: true,
      allowedHosts,
      proxy,
    },
  }
})
