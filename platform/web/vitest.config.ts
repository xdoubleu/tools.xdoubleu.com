import { mergeConfig } from 'vite'
import { defineConfig } from 'vitest/config'
import base from './vite.config.ts'

export default mergeConfig(
  base,
  defineConfig({
    root: import.meta.dirname,
    test: {
      name: 'server',
      globals: true,
      environment: 'node',
      include: ['tests/**/*.test.ts']
    }
  })
)
