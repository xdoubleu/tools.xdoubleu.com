import type { ActionFunctionArgs } from 'react-router'
import { accepted } from '@platform/lib/api.server'
import { booksApi, problemWith, refuse } from '../lib/api.server'
import type { UploadStep } from '../lib/upload'

/** Asks the API what the uploader asks: where to put a book, or to look at one. */
function askApi(visit: ActionFunctionArgs, sent: UploadStep) {
  const api = booksApi(visit)
  switch (sent.step) {
    case 'start':
      return api.POST('/books/uploads', { body: sent.about })
    case 'finish':
      return api.POST('/books/uploads/finished', { body: sent.about })
    default:
      return refuse()
  }
}

/** The steps around a book that the browser itself sends to the store. */
export async function action(visit: ActionFunctionArgs) {
  const answer = await askApi(visit, await visit.request.json())
  const { status } = answer.response
  // The uploader waits, and asks again.
  if (status === 429) return new Response(null, { status })
  const error = problemWith(visit, answer)
  if (!error) accepted(visit, answer)
  return Response.json(error ? { error } : answer.data, { status })
}
