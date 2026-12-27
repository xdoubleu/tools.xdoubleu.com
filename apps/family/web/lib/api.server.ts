import { answered, apiClient, type Visit } from '@platform/lib/api.server'
import type { paths } from './api'

/** Calls the API of Family for the visitor. */
export const familyApi = (visit: Visit) => apiClient<paths>(visit)

/** The visitor's family, and the invites to it and to them. */
export async function myFamily(visit: Visit) {
  return answered(visit, await familyApi(visit).GET('/family'))
}
