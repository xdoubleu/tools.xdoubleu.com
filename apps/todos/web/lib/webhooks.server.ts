import { accepted, type Visit } from '@platform/lib/api.server'
import { todosApi } from './api.server'
import { text } from './forms'

/** The details of a webhook and its token, shown once when it is created or rotated. */
export interface WebhookSecret {
  id: string
  name: string
  token: string
}

/** What handling a webhook form produced: an error, a one-time secret, or a finished change. */
export interface WebhookResult {
  error?: string
  secret?: WebhookSecret
}

/** Handles the forms for a project's webhooks. Tells what is wrong with the name, if anything. */
export async function changeWebhook(visit: Visit, form: FormData): Promise<WebhookResult> {
  const api = todosApi(visit)
  const intent = text(form, 'intent')
  const params = { path: { id: text(form, 'id') } }

  if (intent === 'delete') {
    accepted(visit, await api.DELETE('/todos/webhooks/{id}', { params }))
    return {}
  }

  if (intent === 'rotate') {
    const answer = await api.POST('/todos/webhooks/{id}/rotate', { params })
    if (answer.response.status === 422) return { error: 'Could not rotate the webhook token.' }
    accepted(visit, answer)
    return { secret: answer.data }
  }

  const name = text(form, 'name')
  if (!name) return { error: 'Give the webhook a name.' }

  if (intent === 'rename') {
    const answer = await api.PUT('/todos/webhooks/{id}', { params, body: { name } })
    if (answer.response.status === 422)
      return { error: 'Could not save the webhook. Try a shorter name.' }
    accepted(visit, answer)
    return {}
  }

  const answer = await api.POST('/todos/webhooks', {
    body: { name, projectId: text(form, 'projectId') }
  })
  if (answer.response.status === 422)
    return { error: 'Could not save the webhook. Try a shorter name.' }
  accepted(visit, answer)
  return { secret: answer.data }
}
