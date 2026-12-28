import { redirect } from 'react-router'
import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { gamesApi } from './api.server'

/** Handles the buttons that lists of games have, and goes back to the same place. */
export async function changeList(visit: Visit) {
  const form = await visit.request.formData()
  const { pathname, search } = new URL(visit.request.url)
  const intent = text(form, 'intent')
  const api = gamesApi(visit)
  if (intent === 'refresh') {
    accepted(visit, await api.POST('/games/refresh'))
  } else if (intent === 'favourite' || intent === 'unfavourite') {
    const params = { path: { id: Number(text(form, 'id')) } }
    const body = { favourite: intent === 'favourite' }
    accepted(visit, await api.PUT('/games/library/{id}/favourite', { params, body }))
  } else {
    throw new Response(null, { status: 400 })
  }
  return redirect(pathname + search + anchor(form))
}

/** How fresh the library is, and whether there is a Steam account to get it from. */
export async function loadFreshness(visit: Visit) {
  const api = gamesApi(visit)
  const [refresh, settings] = await Promise.all([
    api.GET('/games/refresh'),
    api.GET('/games/settings')
  ])
  return {
    ...answered(visit, refresh),
    connected: answered(visit, settings).steamUserId !== ''
  }
}

export type Freshness = Awaited<ReturnType<typeof loadFreshness>>
