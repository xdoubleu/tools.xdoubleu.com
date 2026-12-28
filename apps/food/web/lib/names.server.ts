import { answered, type Visit } from '@platform/lib/api.server'
import { foodApi } from './api.server'

/** The names that items have, and how each is bought. */
export const getNames = async (visit: Visit) =>
  answered(visit, await foodApi(visit).GET('/food/item-names'))
