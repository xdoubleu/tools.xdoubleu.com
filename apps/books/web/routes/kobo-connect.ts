import { redirect, type ActionFunctionArgs } from 'react-router'
import { text } from '@platform/lib/forms'
import { startKoboKey } from '../lib/koboKey.server'

/** Sends the visitor to Pocket ID to make a Kobo key for their Kobo. */
export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  return redirect(await startKoboKey(visit, text(form, 'name'), text(form, 'serial')))
}

export function loader() {
  return redirect('/settings')
}
