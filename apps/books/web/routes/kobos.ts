import type { ActionFunctionArgs } from 'react-router'
import { accepted, answered } from '@platform/lib/api.server'
import { booksApi, refuse } from '../lib/api.server'
import type { KoboStep } from '../lib/kobo'

const answer = (body: object, status = 200) =>
  Response.json(body, { status, headers: { 'Cache-Control': 'no-store' } })

async function forget(visit: ActionFunctionArgs, serial: string) {
  const devices = answered(visit, await booksApi(visit).GET('/books/kobo/devices'))
  // Connecting a Kobo again leaves the one from before; without a serial there's no telling.
  for (const { id } of devices.filter((one) => serial && one.serial === serial)) {
    accepted(
      visit,
      await booksApi(visit).DELETE('/books/kobo/devices/{id}', { params: { path: { id } } })
    )
  }
}

/** What the browser asks around a Kobo that the helper on the Mac changes. */
export async function action(visit: ActionFunctionArgs) {
  const asked: KoboStep = await visit.request.json()
  switch (asked.step) {
    case 'forget':
      await forget(visit, asked.serial)
      return answer({})
    default:
      return refuse()
  }
}
