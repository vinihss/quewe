import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/api': 'http://localhost:8087',
      '/healthz': 'http://localhost:8087',
      '/readyz': 'http://localhost:8087',
      '/metrics': 'http://localhost:8087',
    },
  },
})
