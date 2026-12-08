import { useCallback } from 'react'
import useSWR from 'swr'
import { swrKeys } from '@/lib/swrKeys'
import { createServiceClient } from '@/lib/client'
import { FeedService, ItemSignalKind } from '@/lib/gen/feeds/v1/feeds_pb'
import type { ListCuratedFeedResponse } from '@/lib/gen/feeds/v1/feeds_pb'
import { track } from '@/lib/analytics'
import { noFocusRevalidate } from '@/hooks/useFeeds'

// useCuratedFeed lists unread items ranked from the caller's reading history.
export function useCuratedFeed() {
  const client = createServiceClient(FeedService)
  return useSWR<ListCuratedFeedResponse, Error>(
    swrKeys.feedCurated,
    () => client.listCuratedFeed({ limit: 20 }),
    noFocusRevalidate
  )
}

// useRecordItemSignal tells the ranker an item was opened or dismissed, and tracks it.
export function useRecordItemSignal() {
  return useCallback(async (itemId: string, kind: 'opened' | 'dismissed') => {
    track('feeds_item_signal', { kind })
    const client = createServiceClient(FeedService)
    await client.recordItemSignal({
      itemId,
      kind: kind === 'opened' ? ItemSignalKind.OPENED : ItemSignalKind.DISMISSED
    })
  }, [])
}
