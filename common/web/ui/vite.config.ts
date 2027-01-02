import path from 'node:path'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@platform': path.resolve(import.meta.dirname, '../server'),
      '@': path.resolve(import.meta.dirname)
    }
  },
  test: {
    globals: true,
    environment: 'jsdom',
    // Per-file isolation without booting a jsdom per file (4x faster here).
    pool: 'vmThreads',
    setupFiles: ['./vitest.setup.tsx'],
    // Stale Stryker sandboxes hold outdated copies of the tests.
    exclude: ['node_modules', '.stryker-tmp', 'dist'],
    include: ['__tests__/**/*.test.{ts,tsx}', '../../../apps/*/web/**/*.test.{ts,tsx}'],
    // Pages rendered on the server are tested through that server, in Node.
    projects: [{ extends: true, test: { name: 'browser' } }, '../server/vitest.config.ts'],
    coverage: {
      provider: 'v8',
      // The reports directory can be a mount (VM-local build dirs), which
      // vitest's default clean cannot remove.
      clean: false,
      // App code lives outside this package, in apps/<app>/web.
      allowExternal: true,
      include: [
        '../../../apps/*/web/**/*.{ts,tsx}',
        '../server/{app,lib}/**/*.{ts,tsx}',
        'components/**/*.{ts,tsx}',
        'lib/**/*.{ts,tsx}',
        'hooks/**/*.{ts,tsx}',
        'app/**/*.{ts,tsx}'
      ],
      exclude: [
        '**/*.d.ts',
        '../server/app/routes.ts',
        '../../../apps/*/web/routes.ts',
        '../../../apps/*/web/**/*.test.{ts,tsx}',
        '../server/tests/**',
        // Here and not as an option of the command, which would replace this list.
        ...(process.env.COVERAGE_WITHOUT_APPS ? ['../../../apps/**'] : [])
      ],
      // lcov paths from the repo root: the diff gate runs there, over web/ and apps/.
      reporter: ['text', ['lcov', { projectRoot: '../../..' }]],
      // Ratchet: just below current coverage; raise as it improves.
      thresholds: { statements: 94, branches: 89, functions: 93, lines: 95 }
    }
  }
})
