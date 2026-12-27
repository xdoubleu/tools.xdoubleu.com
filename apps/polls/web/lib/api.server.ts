import { apiClient, type Visit } from '@platform/lib/api.server'
import type { components, paths } from './api'

export type Schemas = components['schemas']

/** Calls the API of Polls for the visitor. */
export const pollsApi = (visit: Visit) => apiClient<paths>(visit)
