import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { todosApi } from './api.server'
import { text } from './forms'

/** Where the visitor goes to Pocket ID to make a hook key for a new webhook. */
export async function startWebhook(visit: Visit, name: string, projectId: string) {
  const made = await todosApi(visit).POST('/webhooks/start', { body: { name, projectId } })
  return answered(visit, made).url
}

/** Turns Pocket ID's answer into the new hook and the address it receives on. */
export async function finishWebhook(visit: Visit, state: string, code: string) {
  const answer = await todosApi(visit).POST('/webhooks/finish', { body: { state, code } })
  if (answer.response.status === 422) return undefined
  return answered(visit, answer)
}

/** Renames or deletes a webhook, telling what is wrong with the name if anything. */
export async function changeWebhook(visit: Visit, form: FormData): Promise<string | undefined> {
  const api = todosApi(visit)
  const intent = text(form, 'intent')
  const params = { path: { id: text(form, 'id') } }

  if (intent === 'delete') {
    accepted(visit, await api.DELETE('/webhooks/{id}', { params }))
    return undefined
  }

  const name = text(form, 'name')
  if (!name) return 'Give the webhook a name.'
  if (intent !== 'rename') return 'Could not save the webhook.'

  const answer = await api.PUT('/webhooks/{id}', { params, body: { name } })
  if (answer.response.status === 422) return 'Could not save the webhook. Try a shorter name.'
  accepted(visit, answer)
  return undefined
}
