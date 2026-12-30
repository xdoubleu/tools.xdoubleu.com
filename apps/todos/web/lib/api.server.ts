import { apiClient, type Visit } from '@platform/lib/api.server'
import type { components, paths } from './api'

export type Schemas = components['schemas']

export const BOARD_HEADER = 'X-Todos-Board'
export const BOARD = 'factory'

const local = 'http://todos.local'

/** Whether an address is the board or points back at it. */
export function isBoardPath(path: string | null | undefined): boolean {
  if (!path) return false
  return new URL(path, local).pathname === '/board'
}

/** Whether this visit acts on the admin Factory board. */
export function isBoardVisit(request: Request): boolean {
  const url = new URL(request.url)
  return (
    isBoardPath(url.pathname) ||
    isBoardPath(url.searchParams.get('from')) ||
    isBoardPath(request.headers.get('Referer'))
  )
}

/** Calls the API of Todos for the visitor. */
export const todosApi = (visit: Visit, board = isBoardVisit(visit.request)) => {
  const client = apiClient<paths>(visit)
  if (board) {
    client.use({
      onRequest({ request }) {
        request.headers.set(BOARD_HEADER, BOARD)
      }
    })
  }
  return client
}
