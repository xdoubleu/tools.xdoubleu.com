import type { ActionFunctionArgs } from 'react-router'
import { passOn } from '@platform/lib/api.server'

/** What Slack sends when someone uses the app's page there. The API checks its signature. */
export const action = (visit: ActionFunctionArgs) =>
  passOn(visit, '/slack/events', ['Content-Type', 'X-Slack-Signature', 'X-Slack-Request-Timestamp'])
