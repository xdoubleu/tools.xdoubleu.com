import type { Client } from '@connectrpc/connect'
import { loadEntry, saveEntry } from '@/lib/offline/store'
import { swrKeys } from '@/lib/swrKeys'
import type { FeedService } from '@/lib/gen/feeds/v1/feeds_pb'

const PREFETCH_LIMIT = 100

/** The calls the prefetch makes. */
export type FeedReader = Pick<
  Client<typeof FeedService>,
  'listFeedItems' | 'listCuratedFeed' | 'getFeedItem'
>

let started = false

/**
 * Saves the bodies of up to 100 unread articles from the curated stream and the
 * inbox for offline reading, once per page load and skipping ones already saved. Text only: images aren't cached.
 */
export async function prefetchFeedBodies(client: FeedReader): Promise<void> {
  if (started || !navigator.onLine) return
  started = true
  try {
    const [inbox, curated] = await Promise.all([
      client.listFeedItems({ limit: PREFETCH_LIMIT }),
      client.listCuratedFeed({ limit: PREFETCH_LIMIT })
    ])
    const seen = new Set<string>()
    const items = [
      ...curated.items.flatMap((c) => (c.item ? [c.item] : [])),
      ...inbox.items.filter((i) => !i.readAt)
    ]
    for (const item of items) {
      if (seen.has(item.id)) continue
      seen.add(item.id)
      const key = swrKeys.feedItem(item.id)
      if (!item.hasContent || (await loadEntry(key))) continue
      await saveEntry(key, await client.getFeedItem({ itemId: item.id }))
    }
  } catch {
    // Best effort: a later visit retries what's missing.
    started = false
  }
}
