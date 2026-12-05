import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  build: {
    // Embedded into the Go binary and served at / (internal/api/api.go).
    outDir: '../internal/api/web/dist',
    emptyOutDir: true,
  },
  server: {
    // The Go server (make serve, or docker compose up) answers the API.
    // Proxying keeps requests same-origin, as they will be in production.
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
})
