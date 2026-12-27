import * as Sentry from '@sentry/react'
import { reactRouterBrowserTracingIntegration } from '@sentry/react/react-router'
import { getSentryDsn, getRelease } from '@/lib/env'

Sentry.init({
  dsn: getSentryDsn(),
  release: getRelease(),
  // Names pageload/navigation transactions by route (e.g. /books/:id/read).
  integrations: [reactRouterBrowserTracingIntegration()],
  tracesSampleRate: 1.0,
  // A stale tab asking for a chunk the next deploy removed; a reload fixes it.
  ignoreErrors: [/Importing a module script failed/, /Failed to fetch dynamically imported module/],
  // v11 defaults to collecting everything; keep the restrictive v10 baseline.
  dataCollection: {
    userInfo: false,
    cookies: false,
    httpHeaders: {
      request: { deny: ['forwarded', '-ip', 'remote-', 'via', '-user'] },
      response: { deny: ['forwarded', '-ip', 'remote-', 'via', '-user'] }
    },
    httpBodies: [],
    urlQueryParams: { deny: ['forwarded', '-ip', 'remote-', 'via', '-user', 'token', 'code'] },
    genAI: { inputs: false, outputs: false },
    databaseQueryData: false,
    graphQL: { document: false, variables: false }
  }
})
