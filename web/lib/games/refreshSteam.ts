import { getApiUrl } from '@/lib/env'

/** Asks the API to refresh the Steam progress. */
export function refreshSteam(): Promise<Response> {
  return fetch(`${getApiUrl()}/games/api/progress/steam/refresh`, {
    method: 'POST',
    credentials: 'include'
  })
}
