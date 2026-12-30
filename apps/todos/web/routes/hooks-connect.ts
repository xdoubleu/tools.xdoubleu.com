import { redirect, type ActionFunctionArgs } from 'react-router'
import { text } from '@platform/lib/forms'
import { startWebhook } from '../lib/webhooks.server'

/** Sends the visitor to Pocket ID to make a hook key for a new webhook. */
export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  return redirect(await startWebhook(visit, text(form, 'name'), text(form, 'projectId')))
}

export function loader() {
  return redirect('/')
}
