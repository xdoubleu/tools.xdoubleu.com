import { existsSync, readdirSync } from 'node:fs'
import path from 'node:path'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { sentryVitePlugin } from '@sentry/vite-plugin'
import { defineConfig, loadEnv, type Plugin } from 'vite'
import pages from '../config/pages.json' with { type: 'json' }
import { serviceWorkerScript } from './lib/offline/serviceWorker.ts'

// An app that still has its old pages here keeps working offline.
const hasOldPages = (file: string) => {
  const app = file.split('/')[1]
  return [`../apps/${app}/web/pages`, `app/${app}`].some((folder) =>
    existsSync(path.resolve(import.meta.dirname, folder))
  )
}

// The api serves /env.js in production (cmd/api/spa.go); the dev server
// serves the same window.__ENV__ from the shell environment or .env files.
function devEnv(env: Record<string, string>): Plugin {
  return {
    name: 'dev-env',
    apply: 'serve',
    configureServer(server) {
      server.middlewares.use('/env.js', (_req, res) => {
        const values = {
          API_URL: env.API_URL ?? '',
          SENTRY_DSN_WEB: env.SENTRY_DSN_WEB ?? '',
          RELEASE: env.RELEASE ?? 'dev',
          KOBO_GATEWAY_RELEASE: env.KOBO_GATEWAY_RELEASE ?? 'dev',
          POSTHOG_KEY: env.POSTHOG_KEY ?? '',
          POSTHOG_HOST: env.POSTHOG_HOST ?? ''
        }
        res.setHeader('Content-Type', 'application/javascript; charset=utf-8')
        res.end(`window.__ENV__=${JSON.stringify(values)}`)
      })
    }
  }
}

// Emits sw.js with the build's hashed files as its precache list. The api
// swaps the __OFFLINE_ENABLED__ token at request time (OFFLINE_DISABLED kill
// switch), so one build serves every environment.
function serviceWorkerPlugin(publicDir: string): Plugin {
  return {
    name: 'service-worker',
    apply: 'build',
    generateBundle(_options, bundle) {
      // public/ files are copied after the bundle is generated, so list them
      // here. downloads/ holds the large kobo-gateway artifacts.
      const staticFiles = readdirSync(publicDir, { recursive: true, withFileTypes: true })
        .filter((entry) => entry.isFile())
        .map((entry) => path.relative(publicDir, path.join(entry.parentPath, entry.name)))
        .map((name) => name.split(path.sep).join('/'))
        .filter((name) => !name.startsWith('downloads/'))
      const emitted = Object.keys(bundle).filter((name) => !name.endsWith('.map'))
      const precache = [...new Set([...emitted, ...staticFiles])]
      this.emitFile({
        type: 'asset',
        fileName: 'sw.js',
        source: serviceWorkerScript('__OFFLINE_ENABLED__', precache, [
          ...new Set(
            pages
              .filter((page) => !hasOldPages(page.file))
              .map((page) => `/${page.file.split('/')[1]}`)
          )
        ])
      })
    }
  }
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const sentryToken = process.env.SENTRY_AUTH_TOKEN
  return {
    plugins: [
      react(),
      tailwindcss(),
      devEnv(env),
      serviceWorkerPlugin(path.resolve(import.meta.dirname, 'public')),
      sentryVitePlugin({
        org: process.env.SENTRY_ORG,
        project: process.env.SENTRY_PROJECT,
        authToken: sentryToken,
        release: {
          name: process.env.RELEASE || 'dev',
          // Links commits so `Fixes <SHORT-ID>` in a commit resolves the
          // issue; needs the Sentry GitHub integration.
          setCommits: { auto: true, ignoreMissing: true, ignoreEmpty: true }
        },
        // A commit-association failure must not fail the image build.
        errorHandler: (err) => console.warn(`sentry: ${err.message}`),
        sourcemaps: { filesToDeleteAfterUpload: ['dist/**/*.map'] },
        // Without a token the plugin skips the source-map upload.
        disable: !sentryToken,
        silent: !process.env.CI
      })
    ],
    resolve: {
      alias: {
        '@platform': path.resolve(import.meta.dirname, '../platform/web'),
        '@': path.resolve(import.meta.dirname)
      }
    },
    server: { port: 3000, strictPort: false },
    build: {
      outDir: 'dist',
      sourcemap: sentryToken ? 'hidden' : false,
      chunkSizeWarningLimit: 1500
    },
    test: {
      globals: true,
      environment: 'jsdom',
      // Per-file isolation without booting a jsdom per file (4x faster here).
      pool: 'vmThreads',
      setupFiles: ['./vitest.setup.tsx'],
      // Stale Stryker sandboxes hold outdated copies of the tests.
      exclude: ['node_modules', '.stryker-tmp', 'dist'],
      include: ['__tests__/**/*.test.{ts,tsx}', '../apps/*/web/**/*.test.{ts,tsx}'],
      // Pages rendered on the server are tested through that server, in Node.
      projects: [{ extends: true, test: { name: 'browser' } }, '../platform/web/vitest.config.ts'],
      coverage: {
        provider: 'v8',
        // The reports directory can be a mount (VM-local build dirs), which
        // vitest's default clean cannot remove.
        clean: false,
        // App code lives outside this package, in apps/<app>/web.
        allowExternal: true,
        include: [
          '../apps/*/web/**/*.{ts,tsx}',
          '../platform/web/{app,lib}/**/*.{ts,tsx}',
          'components/**/*.{ts,tsx}',
          'lib/**/*.{ts,tsx}',
          'hooks/**/*.{ts,tsx}',
          'app/**/*.{ts,tsx}',
          'src/**/*.{ts,tsx}'
        ],
        exclude: [
          'lib/gen/**',
          '**/*.d.ts',
          'src/main.tsx',
          '../platform/web/app/routes.ts',
          '../apps/*/web/**/*.test.{ts,tsx}',
          // Here and not as an option of the command, which would replace this list.
          ...(process.env.COVERAGE_WITHOUT_APPS ? ['../apps/**'] : [])
        ],
        // lcov paths from the repo root: the diff gate runs there, over web/ and apps/.
        reporter: ['text', ['lcov', { projectRoot: '..' }]],
        // Ratchet: just below current coverage; raise as it improves.
        thresholds: { statements: 94, branches: 89, functions: 93, lines: 95 }
      }
    }
  }
})
