import { useCallback, useEffect, useRef, useState } from 'react'
import SwipeCard from '@/components/feeds/SwipeCard'
import ArticleReaderDialog from '@/components/feeds/ArticleReaderDialog'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { UndoToast } from '@/components/ui/undo-toast'
import { track } from '@/lib/analytics'
import { useCuratedFeed, useRecordItemSignal } from '@/hooks/useCuratedFeed'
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
        {entry.source && <p className="text-xs text-muted">{entry.source}</p>}
        {entry.summary && <p className="line-clamp-2 text-sm text-fg">{entry.summary}</p>}
        {entry.why && <p className="text-xs text-subtle">{entry.why}</p>}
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

// The ranked stream: swipe or press Dismiss to hide a card, Undo within the toast window to bring
// it back. The dismiss signal is only sent once the undo window closes.
export default function FeedCuratedClient() {
  const { data, error, isLoading } = useCuratedFeed()
  const record = useRecordItemSignal()
  const [hidden, setHidden] = useState<Set<string>>(new Set())
  const [undo, setUndo] = useState<{ id: string; key: string } | null>(null)
  const pending = useRef<string | null>(null)

  const flush = useCallback(() => {
    const id = pending.current
    pending.current = null
    if (id) void record(id, 'dismissed')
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

  const entries = (data?.items ?? []).filter((e) => e.item && !hidden.has(e.item.id))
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
        </div>
      )}
      {undo && <UndoToast key={undo.key} message="Dismissed" onUndo={restore} onDismiss={settle} />}
    </>
  )
}
