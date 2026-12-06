import { useCallback } from 'react'
import useSWR from 'swr'
import { swrKeys } from '@/lib/swrKeys'
import { createServiceClient } from '@/lib/client'
import { FeedService } from '@/lib/gen/feeds/v1/feeds_pb'
import type { GetDropSuggestionsResponse } from '@/lib/gen/feeds/v1/feeds_pb'
import { noFocusRevalidate } from '@/hooks/useFeeds'
import { enqueueWrite, sendWrite } from '@/lib/offline/outbox'
import { dismissDropSuggestionWrite } from '@/lib/feeds/offlineWrites'

// useDropSuggestions lists the feeds worth unsubscribing from: failing to
// poll, or almost always dismissed.
export function useDropSuggestions() {
  const client = createServiceClient(FeedService)
  return useSWR<GetDropSuggestionsResponse, Error>(
    swrKeys.feedDropSuggestions,
    () => client.getDropSuggestions({}),
    noFocusRevalidate
  )
}

// useDismissDropSuggestion stops suggesting to drop a feed for good.
export function useDismissDropSuggestion() {
  return useCallback(async (feedId: string) => {
    await sendWrite(enqueueWrite(dismissDropSuggestionWrite, { feedId }))
  }, [])
}
