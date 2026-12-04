import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// The Go server answers the API, the MCP endpoint and OAuth during development.
const backend = 'http://localhost:8080'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, './src'),
    },
  },
  build: {
    outDir: 'dist',
    // dist/.gitkeep comes back from public/.gitkeep on every build (web/embed.go needs it).
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/api': backend,
      '/mcp': backend,
      '/oauth': backend,
      '/.well-known': backend,
      '/wrapped-view': backend,
      '/w/': backend,
    },
  },
  test: {
    include: ['src/**/*.test.{ts,tsx}'],
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    testTimeout: 15000,
  },
})
