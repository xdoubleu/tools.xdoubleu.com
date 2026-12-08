import { useCallback, useMemo } from 'react'
import useSWR from 'swr'
import { swrKeys } from '@/lib/swrKeys'
import { createServiceClient } from '@/lib/client'
import { FeedService, ItemSignalKind } from '@/lib/gen/feeds/v1/feeds_pb'
import type { ListCuratedFeedResponse } from '@/lib/gen/feeds/v1/feeds_pb'
import { track } from '@/lib/analytics'
import { recordItemSignalWrite } from '@/lib/feeds/offlineWrites'
import { enqueueWrite } from '@/lib/offline/outbox'
import { noFocusRevalidate } from '@/hooks/useFeeds'

const CURATED_PAGE_SIZE = 20

// useCuratedFeed lists the first page of unread items ranked from the caller's reading history.
export function useCuratedFeed() {
  const client = createServiceClient(FeedService)
  return useSWR<ListCuratedFeedResponse, Error>(
    swrKeys.feedCurated,
    () => client.listCuratedFeed({ limit: CURATED_PAGE_SIZE }),
    noFocusRevalidate
  )
}

// useFetchCuratedPage loads the page of ranked items starting at `offset`.
export function useFetchCuratedPage() {
  const client = useMemo(() => createServiceClient(FeedService), [])
  return useCallback(
    (offset: number) =>
      client
        .listCuratedFeed({ limit: CURATED_PAGE_SIZE, offset })
        .then((r) => ({ items: r.items, hasMore: r.hasMore })),
    [client]
  )
}

// useRecordItemSignal tells the ranker an item was opened or dismissed, and tracks it. It goes
// through the offline outbox, so it works without a connection.
export function useRecordItemSignal() {
  return useCallback(async (itemId: string, kind: 'opened' | 'dismissed') => {
    track('feeds_item_signal', { kind })
    await enqueueWrite(recordItemSignalWrite, {
      itemId,
      kind: kind === 'opened' ? ItemSignalKind.OPENED : ItemSignalKind.DISMISSED
    })
  }, [])
}
