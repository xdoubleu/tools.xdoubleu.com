import { redirect, type ActionFunctionArgs } from 'react-router'
import { startGatewayKey } from '../lib/koboKey.server'

/** Sends the visitor to Pocket ID to make a key for the helper's updates. */
export async function action(visit: ActionFunctionArgs) {
  return redirect(await startGatewayKey(visit))
}

export function loader() {
  return redirect('/settings')
}
