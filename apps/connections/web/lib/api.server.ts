import { apiClient, type Visit } from '@platform/lib/api.server'
import type { components, paths } from './api'

export type Connection = components['schemas']['Connection']

/** Calls the API of Connections for the visitor. */
export const connectionsApi = (visit: Visit) => apiClient<paths>(visit)
