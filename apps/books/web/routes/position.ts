import type { ActionFunctionArgs } from 'react-router'
import { accepted } from '@platform/lib/api.server'
import { booksApi, loadBook, type Schemas } from '../lib/api.server'

/** Keeps where the reader is. The API checks what was sent. */
export async function action(visit: ActionFunctionArgs) {
  const { entry } = await loadBook(visit, visit.params.id)
  const params = { path: { id: entry.book.id } }
  const sent: Omit<Schemas['NewReadingBody'], 'source'> = await visit.request.json()
  const body = { ...sent, source: 'web' as const }
  accepted(visit, await booksApi(visit).PUT('/books/library/{id}/reading', { params, body }))
  return new Response(null, { status: 204 })
}
