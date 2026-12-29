import { redirect, type ActionFunctionArgs } from 'react-router'
import { text } from '@platform/lib/forms'
import { startCalendarKey } from '../lib/calendar.server'

/** Sends the visitor to Pocket ID to make a calendar key for their plan. */
export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  return redirect(await startCalendarKey(visit, text(form, 'plan')))
}

export function loader() {
  return redirect('/')
}
