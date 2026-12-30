import type { ActionFunctionArgs } from 'react-router'
import { passOn } from '@platform/lib/api.server'

/** PostHog posts here once the gateway has checked the ingest key. */
export const action = (visit: ActionFunctionArgs) =>
  passOn(visit, '/ingest/posthog', ['Content-Type', 'X-User-Id', 'X-User-Groups'])
