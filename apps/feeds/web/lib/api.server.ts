import { answered, apiClient, type Visit } from '@platform/lib/api.server'
import type { components, paths } from './api'
import { nameOf } from './names'

export type Schemas = components['schemas']

/** Calls the API of Feeds for the visitor. */
export const feedsApi = (visit: Visit) => apiClient<paths>(visit)

export async function loadFeeds(visit: Visit): Promise<Schemas['Subscription'][]> {
  return answered(visit, await feedsApi(visit).GET('/feeds/subscriptions'))
}

/** What to call the feed with an ID. */
export async function loadNames(visit: Visit): Promise<Record<string, string>> {
  const all = await loadFeeds(visit)
  return Object.fromEntries(all.map((feed) => [feed.id, nameOf(feed)]))
}
