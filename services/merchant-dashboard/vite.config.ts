import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
  ],
  server: {
    port: 5173,
    proxy: {
      // Merchant API (auth, dashboard, search) → port 8081
      '/api': {
        target: 'http://localhost:8081',
        changeOrigin: true,
      },
      // BNPL Engine (orders, installments) → port 8080
      // We use /bnpl as a prefix so Vite can tell the two apart.
      // The rewrite strips /bnpl before forwarding, so the engine
      // receives /api/v1/orders — exactly what it expects.
      '/bnpl': {
        target: 'http://localhost:8080',
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/bnpl/, ''),
      },
    },
  },
})
