import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

const shared = fileURLToPath(new URL('../../shared', import.meta.url))

export default defineConfig({
  base: '/portal/',
  plugins: [react(), tailwindcss()],
  resolve: { alias: { '@shared': shared } },
  build: { outDir: '../../dist/portal', emptyOutDir: true },
  server: {
    port: 13710,
    strictPort: true,
    proxy: { '/api': { target: 'http://127.0.0.1:8080', ws: true } },
  },
  preview: { port: 13711, strictPort: true },
})
