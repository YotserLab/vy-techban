import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  resolve: {
    alias: { '@shared': fileURLToPath(new URL('./shared', import.meta.url)) },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./shared/test-setup.ts'],
    include: ['apps/**/*.test.{ts,tsx}', 'shared/**/*.test.{ts,tsx}'],
  },
})
