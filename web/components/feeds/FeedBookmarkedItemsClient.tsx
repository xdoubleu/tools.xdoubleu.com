import { useMemo } from 'react'
import { useFeeds, useFeedItems, useFetchFeedItemsPage } from '@/hooks/useFeeds'
import { usePaginatedList } from '@/hooks/usePaginatedList'
import FeedBookmarkButton from '@/components/feeds/FeedBookmarkButton'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { LoadMoreButton } from '@/components/ui/LoadMoreButton'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { formatDate } from '@/lib/dates'
import { feedLabel } from '@/lib/feeds/feedLabel'

// The bookmarked items, newest first; the star removes one.
export default function FeedBookmarkedItemsClient() {
  const { data: feedsData } = useFeeds()
  const { data, error, isLoading } = useFeedItems(false, undefined, true)
  const fetchPage = useFetchFeedItemsPage(false, undefined, true)
  const initialPage = useMemo(
    () => ({ items: data?.items ?? [], hasMore: data?.hasMore ?? false }),
    [data]
  )
  const { items, hasMore, loading, loadMore } = usePaginatedList(
    initialPage,
    fetchPage,
    (a, b) => a.id === b.id
  )
  const feedTitles = useMemo(
    () => new Map((feedsData?.feeds ?? []).map((f) => [f.id, feedLabel(f)])),
    [feedsData]
  )

  if (isLoading) return <LoadingState placement="inline" label="saved items" />
  if (error) return <ErrorState placement="inline" what="saved items" />
  if (items.length === 0) return <EmptyState placement="inline">No saved items.</EmptyState>

  return (
    <div className="space-y-4">
      <ul className="space-y-2">
        {items.map((item) => (
          <li key={item.id}>
            <Card padding="sm" className="flex items-start gap-2">
              <div className="min-w-0 flex-1 space-y-1">
                <Button
                  asChild
                  variant="link"
                  className="h-auto min-w-0 justify-start p-0 text-left text-sm font-semibold text-fg wrap-anywhere hover:text-accent"
                >
                  <a href={item.sourceUrl} target="_blank" rel="noopener noreferrer">
                    {item.title}
                  </a>
                </Button>
                <p className="text-xs text-muted wrap-anywhere">
                  {[feedTitles.get(item.feedId) ?? 'Unknown feed', formatDate(item.publishedAt)]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
              </div>
              <FeedBookmarkButton itemId={item.id} bookmarked={item.bookmarked} />
            </Card>
          </li>
        ))}
      </ul>
      {hasMore && <LoadMoreButton onClick={() => void loadMore()} loading={loading} />}
    </div>
  )
}
