import { apiClient, type Visit } from '@platform/lib/api.server'
import type { components, paths } from './api'

export type Schemas = components['schemas']

/** Calls the API of Trains for the visitor. */
export const trainsApi = (visit: Visit) => apiClient<paths>(visit)
