import { apiClient, type Visit } from '@platform/lib/api.server'
import type { components, paths } from './api'

export type Schemas = components['schemas']

/** Calls the API of Games for the visitor. */
export const gamesApi = (visit: Visit) => apiClient<paths>(visit)
