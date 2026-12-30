import { answered, type Visit } from '@platform/lib/api.server'
import { alertsApi } from './api.server'

/** Where the visitor goes to Pocket ID to make an ingest key. */
export async function startIngestKey(visit: Visit) {
  const made = await alertsApi(visit).POST('/settings/ingest-key')
  return answered(visit, made).url
}

/** Turns Pocket ID's answer into the ingest key. */
export async function finishIngestKey(visit: Visit, state: string, code: string) {
  const answer = await alertsApi(visit).POST('/settings/ingest-key/finish', {
    body: { state, code }
  })
  if (answer.response.status === 422) return undefined
  return answered(visit, answer)
}
