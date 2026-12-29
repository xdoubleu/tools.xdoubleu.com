import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { foodApi, refuse } from './api.server'

const SLOTS = ['breakfast', 'noon', 'evening'] as const

/** What a plan's calendar leaves out. */
export async function getCalendar(visit: Visit, id: string) {
  const params = { path: { id } }
  return answered(visit, await foodApi(visit).GET('/food/plans/{id}/calendar', { params }))
}

/** Saves what the calendar form asks. */
export async function changeCalendar(visit: Visit, id: string, intent: string, form: FormData) {
  if (intent !== 'calendar') refuse()
  const params = { path: { id } }
  const hidden = form.getAll('hide')
  const body = {
    hideSlots: SLOTS.filter((slot) => hidden.includes(slot)),
    hidePast: form.has('hidePast')
  }
  accepted(visit, await foodApi(visit).PUT('/food/plans/{id}/calendar', { params, body }))
}

/** Where the visitor goes to Pocket ID to make a calendar key for a plan. */
export async function startCalendarKey(visit: Visit, plan: string) {
  const params = { path: { id: plan } }
  const made = await foodApi(visit).POST('/food/plans/{id}/calendar/key', { params })
  return answered(visit, made).url
}

/** Turns Pocket ID's answer into the key and the plan it is for. */
export async function finishCalendarKey(visit: Visit, state: string, code: string) {
  const answer = await foodApi(visit).POST('/food/calendar/key', { body: { state, code } })
  if (answer.response.status === 422) return undefined
  return answered(visit, answer)
}
