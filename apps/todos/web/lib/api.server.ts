import { answered, apiClient, type Visit } from '@platform/lib/api.server'
import type { components, paths } from './api'

export type Schemas = components['schemas']

/** Calls the API of Todos for the visitor. */
export const todosApi = (visit: Visit) => apiClient<paths>(visit)

type Outcome = { response: Response }

/** For a change whose answer the page doesn't need: like `answered`, when it was refused. */
export function accepted(visit: Visit, { response }: Outcome) {
  if (!response.ok) answered(visit, { response })
}
