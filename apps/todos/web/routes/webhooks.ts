import type { ActionFunctionArgs } from 'react-router'
import { passOn } from '@platform/lib/api.server'

/** Sends a hook delivery on to the API for the person the gateway signed in. */
export const action = (visit: ActionFunctionArgs) =>
  passOn(visit, `/webhooks/${encodeURIComponent(String(visit.params.id))}`, [
    'Content-Type',
    'X-User-Id',
    'X-User-Groups'
  ])
