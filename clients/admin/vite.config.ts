import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const brainTarget = env.VITE_BRAIN_URL || 'http://localhost:8201'

  return {
    plugins: [vue()],
    server: {
      host: true,
      port: 8202,
      strictPort: true,
      proxy: {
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
      },
    },
  }
})
