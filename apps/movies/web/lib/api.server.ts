import { apiClient, type Visit } from '@platform/lib/api.server'
import { isSharedList, LIST_PARAM } from '@/lib/listScope'
import type { components, paths } from './api'

export type Schemas = components['schemas']

/** Calls the API of Movies for the visitor. */
export const moviesApi = (visit: Visit) => apiClient<paths>(visit)

/** Whether a page is about the family's list, which its address says. */
export const isShared = ({ request }: Visit) =>
  isSharedList(new URL(request.url).searchParams.get(LIST_PARAM))

/** How the API calls that list. */
export const listQuery = (shared: boolean) => ({ list: shared ? 'family' : 'mine' }) as const
