import type { ActionFunctionArgs } from 'react-router'
import { passOn } from '@platform/lib/api.server'

/** Where Resend tells that a newsletter came in. The API checks its signature. */
export const action = (visit: ActionFunctionArgs) =>
  passOn(visit, '/feeds/email/inbound', [
    'Content-Type',
    'Svix-Id',
    'Svix-Timestamp',
    'Svix-Signature'
  ])
