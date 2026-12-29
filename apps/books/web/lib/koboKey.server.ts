import { answered, type Visit } from '@platform/lib/api.server'
import { booksApi } from './api.server'

/** Where the visitor goes to Pocket ID to make a Kobo key for their Kobo. */
export async function startKoboKey(visit: Visit, name: string, serial: string) {
  const made = await booksApi(visit).POST('/books/kobo/key', { body: { name, serial } })
  return answered(visit, made).url
}

/** Turns Pocket ID's answer into the key and the connected Kobo. */
export async function finishKoboKey(visit: Visit, state: string, code: string) {
  const answer = await booksApi(visit).POST('/books/kobo/key/finish', {
    body: { state, code }
  })
  if (answer.response.status === 422) return undefined
  return answered(visit, answer)
}
