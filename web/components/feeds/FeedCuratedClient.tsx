import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import SwipeCard from '@/components/feeds/SwipeCard'
import ArticleReaderDialog from '@/components/feeds/ArticleReaderDialog'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { LoadMoreButton } from '@/components/ui/LoadMoreButton'
import { UndoToast } from '@/components/ui/undo-toast'
import FeedBookmarkButton from '@/components/feeds/FeedBookmarkButton'
import { track } from '@/lib/analytics'
import { useCuratedFeed, useFetchCuratedPage, useRecordItemSignal } from '@/hooks/useCuratedFeed'
import { usePrefetchFeedBodies } from '@/hooks/useFeeds'
import { usePaginatedList } from '@/hooks/usePaginatedList'
import { formatDate } from '@/lib/dates'
import { expiresLabel } from '@/lib/feeds/expiry'
import type { CuratedItem } from '@/lib/gen/feeds/v1/feeds_pb'

interface CuratedCardProps {
  entry: CuratedItem
  onOpen: (entry: CuratedItem) => void
  onDismiss: (entry: CuratedItem) => void
  onRead: (entry: CuratedItem) => void
}

function CuratedCard({ entry, onOpen, onDismiss, onRead }: CuratedCardProps) {
  const { item } = entry
  const [readerOpen, setReaderOpen] = useState(false)
  if (!item) return null
  const expiry = expiresLabel(item.expiresAt)
  const open = () => {
    setReaderOpen(true)
    onOpen(entry)
  }
  return (
    <SwipeCard onSwipe={() => onDismiss(entry)}>
      <Card padding="sm" className="flex flex-col gap-2">
        <Button
          type="button"
          variant="link"
          onClick={open}
          className="h-auto min-w-0 justify-start p-0 wrap-anywhere text-left font-semibold text-sm leading-snug text-fg no-underline hover:text-accent"
        >
          {item.title}
        </Button>
        <div className="flex items-center justify-between gap-2">
          <p className="min-w-0 text-xs text-muted">
            {[entry.source, formatDate(item.publishedAt)].filter(Boolean).join(' · ')}
          </p>
          <FeedBookmarkButton itemId={item.id} bookmarked={item.bookmarked} />
        </div>
        {entry.summary && <p className="line-clamp-2 text-sm text-fg">{entry.summary}</p>}
        {entry.why && <p className="text-xs text-subtle">{entry.why}</p>}
        {expiry && (
          // eslint-disable-next-line ui/use-primitives -- expiry countdown, not an error
          <p className="text-xs font-medium text-danger">{expiry}</p>
        )}
        <div className="hidden justify-end gap-2 lg:flex">
          <Button type="button" variant="ghost" size="sm" onClick={() => onDismiss(entry)}>
            Dismiss
          </Button>
          <Button type="button" size="sm" onClick={open}>
            Read
          </Button>
        </div>
        <ArticleReaderDialog
          item={item}
          open={readerOpen}
          onOpenChange={setReaderOpen}
          onMarkRead={() => onRead(entry)}
          onSettled={() => undefined}
        />
      </Card>
    </SwipeCard>
  )
}

type UndoState = { id: string; key: string }

// The ranked stream: swipe or press Dismiss to hide a card, Undo within the toast window to bring
// it back. The dismiss signal is only sent once the undo window closes.
export default function FeedCuratedClient() {
  usePrefetchFeedBodies()
  const { data, error, isLoading } = useCuratedFeed()
  const fetchCurated = useFetchCuratedPage()
  const record = useRecordItemSignal()
  const initialPage = useMemo(
    () => ({ items: data?.items ?? [], hasMore: data?.hasMore ?? false }),
    [data]
  )
  // Dismissals already sent no longer count towards the server's offset.
  const sent = useRef(new Set<string>())
  const loaded = useRef<CuratedItem[]>([])
  const fetchPage = useCallback(
    () => fetchCurated(loaded.current.filter((e) => !sent.current.has(e.item?.id ?? '')).length),
    [fetchCurated]
  )
  const {
    items: all,
    hasMore,
    loading: loadingMore,
    loadMore
  } = usePaginatedList(initialPage, fetchPage, (a, b) => a.item?.id === b.item?.id)
  loaded.current = all
  const [hidden, setHidden] = useState<Set<string>>(new Set())
  const [undo, setUndo] = useState<UndoState | null>(null)
  const pending = useRef<string | null>(null)

  const flush = useCallback(() => {
    const id = pending.current
    pending.current = null
    if (!id) return
    sent.current.add(id)
    void record(id, 'dismissed')
  }, [record])
  useEffect(() => flush, [flush])

  const dismiss = (entry: CuratedItem) => {
    const id = entry.item?.id
    if (!id) return
    flush()
    pending.current = id
    setHidden((prev) => new Set(prev).add(id))
    setUndo({ id, key: crypto.randomUUID() })
  }
  const restore = () => {
    if (!undo) return
    pending.current = null
    setHidden((prev) => {
      const next = new Set(prev)
      next.delete(undo.id)
      return next
    })
    setUndo(null)
  }
  const settle = useCallback(() => {
    flush()
    setUndo(null)
  }, [flush])

  if (isLoading) return <LoadingState placement="page" />
  if (error) return <ErrorState placement="page" what="the curated feed" />

  const entries = all.filter((e) => e.item && !hidden.has(e.item.id))
  return (
    <>
      {entries.length === 0 ? (
        <EmptyState>Nothing to read right now.</EmptyState>
      ) : (
        <div className="mx-auto flex max-w-xl flex-col gap-3">
          {entries.map((entry) => (
            <CuratedCard
              key={entry.item?.id}
              entry={entry}
              onOpen={(e) => e.item && void record(e.item.id, 'opened')}
              onDismiss={dismiss}
              onRead={() => track('feeds_item_signal', { kind: 'read' })}
            />
          ))}
          {hasMore && <LoadMoreButton onClick={() => void loadMore()} loading={loadingMore} />}
        </div>
      )}
      {undo && <UndoToast key={undo.key} message="Dismissed" onUndo={restore} onDismiss={settle} />}
    </>
  )
}
