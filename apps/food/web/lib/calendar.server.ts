import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { foodApi, refuse } from './api.server'

const SLOTS = ['breakfast', 'noon', 'evening'] as const

/** The calendar of a plan, with its link as a calendar app needs it. */
export async function getCalendar(visit: Visit, id: string) {
  const params = { path: { id } }
  const settings = answered(
    visit,
    await foodApi(visit).GET('/food/plans/{id}/calendar', { params })
  )
  const url = new URL(settings.path, visit.request.url)
  // TLS ends at the proxy, so the server itself is asked over http.
  if (process.env.NODE_ENV === 'production') url.protocol = 'https:'
  return { settings, url: url.href }
}

/** Saves what the calendar form asks, or replaces the link. */
export async function changeCalendar(visit: Visit, id: string, intent: string, form: FormData) {
  const params = { path: { id } }
  const api = foodApi(visit)
  if (intent === 'new-link') {
    accepted(visit, await api.POST('/food/plans/{id}/calendar/new-link', { params }))
    return
  }
  if (intent !== 'calendar') refuse()
  const hidden = form.getAll('hide')
  const body = {
    hideSlots: SLOTS.filter((slot) => hidden.includes(slot)),
    hidePast: form.has('hidePast')
  }
  accepted(visit, await api.PUT('/food/plans/{id}/calendar', { params, body }))
}
