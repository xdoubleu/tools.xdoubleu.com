import { useCallback, useMemo, useState, type Dispatch } from 'react'
import { useFeeds } from '@/hooks/useFeeds'
import { useExpiredFeedItems, useFetchExpiredFeedItemsPage } from '@/hooks/useFeedExpiry'
import {
  useFetchFilteredFeedItemsPage,
  useFilteredFeedItems,
  useRestoreFeedItem
} from '@/hooks/useFeedFilteredItems'
import { usePaginatedList } from '@/hooks/usePaginatedList'
import FeedItemCategories from '@/components/feeds/FeedItemCategories'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { FieldError } from '@/components/ui/field-error'
import { LoadMoreButton } from '@/components/ui/LoadMoreButton'
import { Select } from '@/components/ui/select'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { formatDate } from '@/lib/dates'
import { feedLabel } from '@/lib/feeds/feedLabel'
import { FilterRuleKind } from '@/lib/gen/feeds/v1/feeds_pb'
import type { FilterRule, Item } from '@/lib/gen/feeds/v1/feeds_pb'

type Reason = 'expired' | 'filtered'

interface HiddenItem {
  item: Item
  reason: Reason
  at: string
}

const sameItem = (a: Item, b: Item) => a.id === b.id

type FilterReasonProps = { rule?: FilterRule; scope: string }

function FilterReason({ rule, scope }: FilterReasonProps) {
  if (!rule) return <>Rule deleted</>
  const kind = rule.kind === FilterRuleKind.CATEGORY ? 'Category is' : 'Title contains'
  return (
    <>
      {kind} <em>{rule.value}</em> · {scope}
    </>
  )
}

// Named type, not an inline function type: StrykerJS's instrumenter crashes
// printing a TS function type.
interface HiddenItemRowProps {
  entry: HiddenItem
  feedTitles: ReadonlyMap<string, string>
  onRestored: Dispatch<Item>
}

function HiddenItemRow({ entry, feedTitles, onRestored }: HiddenItemRowProps) {
  const { item, reason } = entry
  const restore = useRestoreFeedItem()
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const feedTitle = (id: string) => feedTitles.get(id) ?? 'Unknown feed'
  const rule = item.filterRule

  const submit = async () => {
    setBusy(true)
    setFailed(false)
    try {
      await restore(item.id)
      onRestored(item)
    } catch {
      setFailed(true)
      setBusy(false)
    }
  }

  return (
    <li>
      <Card padding="sm" className="flex flex-col gap-2 sm:flex-row sm:items-start">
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
          <p className="text-xs text-muted wrap-anywhere">{feedTitle(item.feedId)}</p>
          <FeedItemCategories categories={item.categories} />
          {reason === 'filtered' && (
            <p className="text-xs text-muted wrap-anywhere">
              <FilterReason
                rule={rule}
                scope={rule?.feedId ? feedTitle(rule.feedId) : 'All feeds'}
              />
            </p>
          )}
          <p className="text-xs text-subtle">
            {reason === 'expired'
              ? `Arrived ${formatDate(item.createdAt)} · expired ${formatDate(entry.at)}`
              : `Filtered ${formatDate(entry.at)}`}
          </p>
          <FieldError>{failed && 'Restoring failed. Please try again.'}</FieldError>
        </div>
        <Button
          size="sm"
          variant="secondary"
          disabled={busy}
          aria-label={busy ? undefined : `Restore ${item.title}`}
          onClick={() => void submit()}
        >
          {busy ? 'Restoring…' : 'Restore'}
        </Button>
      </Card>
    </li>
  )
}

type FeedHiddenItemsClientProps = { initialFeedId?: string }

// Items hidden from the stream, expired or filtered, newest first, each with a Restore action.
export default function FeedHiddenItemsClient({ initialFeedId }: FeedHiddenItemsClientProps) {
  const [feedId, setFeedId] = useState<string | undefined>(initialFeedId || undefined)
  const { data: feedsData } = useFeeds()

  const expired = useExpiredFeedItems(feedId)
  const fetchExpired = useFetchExpiredFeedItemsPage(feedId)
  const expiredFirst = useMemo(
    () => ({ items: expired.data?.items ?? [], hasMore: expired.data?.hasMore ?? false }),
    [expired.data]
  )
  const expiredList = usePaginatedList(expiredFirst, fetchExpired, sameItem)

  const filtered = useFilteredFeedItems(feedId)
  const fetchFiltered = useFetchFilteredFeedItemsPage(feedId)
  const filteredFirst = useMemo(
    () => ({ items: filtered.data?.items ?? [], hasMore: filtered.data?.hasMore ?? false }),
    [filtered.data]
  )
  const filteredList = usePaginatedList(filteredFirst, fetchFiltered, sameItem)

  // Hidden at once; the refetch that drops them may still be in flight.
  const [restoredIds, setRestoredIds] = useState<Set<string>>(new Set())
  const [restoredTitle, setRestoredTitle] = useState<string | null>(null)

  const feeds = useMemo(() => feedsData?.feeds ?? [], [feedsData])
  const feedTitles = useMemo(() => new Map(feeds.map((f) => [f.id, feedLabel(f)])), [feeds])
  const handleRestored = useCallback((item: Item) => {
    setRestoredIds((prev) => new Set(prev).add(item.id))
    setRestoredTitle(item.title)
  }, [])

  const visible = useMemo(() => {
    const all: HiddenItem[] = [
      ...expiredList.items.map((item) => ({
        item,
        reason: 'expired' as const,
        at: String(item.expiredAt)
      })),
      ...filteredList.items.map((item) => ({
        item,
        reason: 'filtered' as const,
        at: String(item.filteredAt)
      }))
    ]
    return all
      .filter((e) => !restoredIds.has(e.item.id))
      .sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime())
  }, [expiredList.items, filteredList.items, restoredIds])

  const isLoading = expired.isLoading || filtered.isLoading
  const error = expired.error ?? filtered.error
  const hasMore = expiredList.hasMore || filteredList.hasMore
  const loading = expiredList.loading || filteredList.loading
  const loadMore = () => {
    if (expiredList.hasMore) void expiredList.loadMore()
    if (filteredList.hasMore) void filteredList.loadMore()
  }

  return (
    <div className="space-y-4">
      <div className="flex justify-end">
        <Select
          value={feedId ?? ''}
          onChange={(e) => setFeedId(e.target.value || undefined)}
          aria-label="Filter by feed"
          className="w-full sm:w-auto"
        >
          <option value="">All feeds</option>
          {feeds.map((feed) => (
            <option key={feed.id} value={feed.id}>
              {feedLabel(feed)}
            </option>
          ))}
        </Select>
      </div>

      {restoredTitle && <Alert tone="success">Restored “{restoredTitle}” to the stream.</Alert>}

      {isLoading && <LoadingState placement="inline" label="hidden items" />}
      {error && <ErrorState placement="inline" what="hidden items" />}
      {!isLoading && !error && visible.length === 0 && (
        <EmptyState placement="inline">No hidden items.</EmptyState>
      )}
      {visible.length > 0 && (
        <ul className="space-y-2">
          {visible.map((entry) => (
            <HiddenItemRow
              key={entry.item.id}
              entry={entry}
              feedTitles={feedTitles}
              onRestored={handleRestored}
            />
          ))}
        </ul>
      )}
      {hasMore && <LoadMoreButton onClick={loadMore} loading={loading} />}
    </div>
  )
}
