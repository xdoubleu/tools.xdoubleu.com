import type { Schemas } from './api.server'

/** How often the page asks how far a running refresh has got. */
export const REFRESH_POLL_MS = 2_000

/** Loads the page again, to show the library the finished refresh saved. */
export function reloadPage(target: Pick<Location, 'reload'> = window.location) {
  target.reload()
}

/** How far a Steam refresh has got, as the server knows it. */
export async function fetchRefreshState(signal?: AbortSignal): Promise<Schemas['RefreshState']> {
  const response = await fetch('/refresh-state', { signal })
  if (!response.ok) throw new Error(`Could not read the refresh (${response.status}).`)
  const state: Schemas['RefreshState'] = await response.json()
  return state
}
