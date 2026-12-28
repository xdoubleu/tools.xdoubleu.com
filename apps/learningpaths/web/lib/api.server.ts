import { apiClient, type Visit } from '@platform/lib/api.server'
import type { components, paths } from './api'

export type Schemas = components['schemas']

/** Calls the API of Learning paths for the visitor. */
export const pathsApi = (visit: Visit) => apiClient<paths>(visit)
