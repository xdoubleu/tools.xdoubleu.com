import type { ActionFunctionArgs } from 'react-router'
import { accepted, answered } from '@platform/lib/api.server'
import { booksApi, problemWith, refuse, type Schemas } from '../lib/api.server'
import type { KoboStep } from '../lib/kobo'

const answer = (body: object, status = 200) =>
  // The address of a Kobo holds its secret.
  Response.json(body, { status, headers: { 'Cache-Control': 'no-store' } })

async function connect(visit: ActionFunctionArgs, body: Schemas['NewDeviceBody']) {
  const made = await booksApi(visit).POST('/books/kobo/devices', { body })
  const error = problemWith(visit, made)
  if (error) return answer({ error }, 422)
  const { id, path } = answered(visit, made)
  const url = new URL(path, visit.request.url)
  // TLS ends at the proxy, so the server itself is asked over http.
  if (process.env.NODE_ENV === 'production') url.protocol = 'https:'
  return answer({ id, url: url.href })
}

async function disconnect(visit: ActionFunctionArgs, id: string) {
  const params = { path: { id } }
  accepted(visit, await booksApi(visit).DELETE('/books/kobo/devices/{id}', { params }))
}

async function forget(visit: ActionFunctionArgs, serial: string) {
  const devices = answered(visit, await booksApi(visit).GET('/books/kobo/devices'))
  // Connecting a Kobo again leaves the one from before; without a serial there's no telling.
  for (const { id } of devices.filter((one) => serial && one.serial === serial)) {
    await disconnect(visit, id)
  }
}

/** What the browser asks around a Kobo that the helper on the Mac changes. */
export async function action(visit: ActionFunctionArgs) {
  const asked: KoboStep = await visit.request.json()
  switch (asked.step) {
    case 'connect':
      return connect(visit, { name: asked.name, serial: asked.serial })
    case 'undo':
      await disconnect(visit, asked.id)
      return answer({})
    case 'forget':
      await forget(visit, asked.serial)
      return answer({})
    default:
      return refuse()
  }
}
