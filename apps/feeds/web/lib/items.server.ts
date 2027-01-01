import { redirect } from 'react-router'
import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { feedsApi, type Schemas } from './api.server'
import { firstOf, pageAt, pageWith, shownOn, streamPage } from './paging'

type Listed = { view: 'saved' | 'expired' | 'filtered'; feed?: string }

/** The items on a page outside the stream. */
export function loadItems(visit: Visit, { view, feed }: Listed) {
  return firstOf<Schemas['Item']>(shownOn(new URL(visit.request.url)), async (range) => {
    const query = { ...range, view, feed: feed || undefined }
    return answered(visit, await feedsApi(visit).GET('/items', { params: { query } }))
  })
}

type Change = { id: string; intent: string; finished: boolean }

function send(visit: Visit, { id, intent, finished }: Change) {
  const api = feedsApi(visit)
  const params = { path: { id } }
  switch (intent) {
    case 'bookmark':
      return api.PUT('/items/{id}/bookmark', { params })
    case 'unbookmark':
      return api.DELETE('/items/{id}/bookmark', { params })
    case 'read': {
      const body = finished ? { progress: 100 } : {}
      return api.PUT('/items/{id}/read', { params, body })
    }
    case 'unread':
      return api.DELETE('/items/{id}/read', { params })
    case 'dismiss':
      return api.PUT('/items/{id}/dismissal', { params })
    case 'undismiss':
      return api.DELETE('/items/{id}/dismissal', { params })
    case 'restore':
      return api.POST('/items/{id}/restore', { params })
    default:
      throw new Response(null, { status: 400 })
  }
}

// Sent twice, as with a double tap, these find that it is done already.
const ONCE: Partial<Record<string, number>> = { undismiss: 404, restore: 409 }

/** Where a change leads, if not back to the same place, and what it says there. */
const SAYS: Partial<Record<string, string>> = {
  read: 'read',
  dismiss: 'dismissed',
  restore: 'restored'
}

/**
 * Handles the buttons of an item. `leave` is for the page of the item itself: reading or
 * dismissing it leads back to the stream.
 */
export async function changeItem(visit: Visit, leave?: string) {
  const form = await visit.request.formData()
  const id = leave ?? text(form, 'id')
  const intent = text(form, 'intent')
  const outcome = await send(visit, { id, intent, finished: text(form, 'finished') !== '' })
  if (outcome.response.status !== ONCE[intent]) accepted(visit, outcome)
  // The article's own controls stay on it; the header still leads back to the stream.
  if (leave && text(form, 'stay') !== '') return null

  const says = SAYS[intent]
  const url = new URL(visit.request.url)
  const from = text(form, 'from') || url.searchParams.get('from')
  const page = leave && says ? streamPage(from) : pageAt(url)
  return redirect((says ? pageWith(page, { [says]: id }) : page) + anchor(form))
}
