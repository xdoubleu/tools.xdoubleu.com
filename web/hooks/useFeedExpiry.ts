import { useCallback, useMemo } from 'react'
import useSWR, { mutate } from 'swr'
import { swrKeys } from '@/lib/swrKeys'
import { DEFAULT_PAGE_SIZE } from '@/lib/pagination'
import { createServiceClient } from '@/lib/client'
import { FeedService } from '@/lib/gen/feeds/v1/feeds_pb'
import type { ListFeedItemsResponse } from '@/lib/gen/feeds/v1/feeds_pb'
import { noFocusRevalidate } from '@/hooks/useFeeds'

// useExpiredFeedItems lists the unread items that outlived their feed's
// lifetime, most recently expired first.
export function useExpiredFeedItems(feedId?: string) {
  const client = createServiceClient(FeedService)
  return useSWR<ListFeedItemsResponse, Error>(
    swrKeys.feedExpiredItems(feedId),
    () => client.listFeedItems({ limit: DEFAULT_PAGE_SIZE, expiredOnly: true, feedId }),
    noFocusRevalidate
  )
}

export function useFetchExpiredFeedItemsPage(feedId?: string) {
  const client = useMemo(() => createServiceClient(FeedService), [])
  return useCallback(
    (offset: number) =>
      client
        .listFeedItems({ limit: DEFAULT_PAGE_SIZE, offset, expiredOnly: true, feedId })
        .then((r) => ({ items: r.items, hasMore: r.hasMore })),
    [client, feedId]
  )
}

// useUpdateFeedExpiry sets a feed's item lifetime in days (0 = never) and
// refetches the feeds and every list showing expiry times.
export function useUpdateFeedExpiry() {
  const client = useMemo(() => createServiceClient(FeedService), [])
  return useCallback(
    async (feedId: string, title: string, expiryDays: number) => {
      await client.updateFeed({ feedId, title, expiryDays })
      await mutate(swrKeys.feeds)
      await mutate((key) => typeof key === 'string' && key.startsWith('/feeds/items'))
    },
    [client]
  )
}
