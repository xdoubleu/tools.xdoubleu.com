import useSWR from 'swr'
import { swrKeys } from '@/lib/swrKeys'
import { DEFAULT_PAGE_SIZE } from '@/lib/pagination'
import { createServiceClient } from '@/lib/client'
import { FeedService, type ListFeedItemsResponse } from '@/lib/gen/feeds/v1/feeds_pb'

// The newest items, for linking one to a learning path's resource.
export function useFeedItems() {
  const client = createServiceClient(FeedService)
  return useSWR<ListFeedItemsResponse, Error>(
    swrKeys.feedItems,
    () => client.listFeedItems({ limit: DEFAULT_PAGE_SIZE }),
    // No refetch on focus: the list is large and tabs switch often.
    { revalidateOnFocus: false }
  )
}
