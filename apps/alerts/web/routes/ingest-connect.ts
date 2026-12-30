import { redirect, type ActionFunctionArgs } from 'react-router'
import { startIngestKey } from '../lib/ingestKey.server'

/** Sends the visitor to Pocket ID to make an ingest key. */
export async function action(visit: ActionFunctionArgs) {
  return redirect(await startIngestKey(visit))
}

export function loader() {
  return redirect('/settings')
}
