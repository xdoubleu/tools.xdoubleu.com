import { useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { LiveForm } from '@platform/components/LiveForm'
import { showDate } from '@platform/lib/times'
import { Button } from '@/components/ui/button'
import type { Schemas } from '../lib/api.server'
import { expiresLabel } from '../lib/expiry'
import { BookmarkButton } from './BookmarkButton'
import { rememberStreamPlace } from '../lib/streamPlace'
import { ItemCard } from './ItemCard'

interface StreamItemProps {
  item: Schemas['StreamItem']
  /** The item after it, where the page lands once this one is gone. */
  next?: string
  timeZone: string
  now: number
  /** The stream address to return to after reading it. */
  from?: string
}

interface SwipeStart {
  x: number
  y: number
  swiping: boolean
  dx: number
}

export function StreamItem({ item, next, timeZone, now, from = '/' }: StreamItemProps) {
  const { id, title, summary, why } = item
  const expires = expiresLabel(item.expiresAt ?? '', now)
  const [drag, setDrag] = useState(0)
  const swipe = useRef<SwipeStart | null>(null)
  const suppressClick = useRef(false)

  function resetSwipe() {
    swipe.current = null
    setDrag(0)
  }

  function submit(intent: string) {
    const row = document.getElementById(`item-${id}`)
    const button = row?.querySelector<HTMLButtonElement>(`button[name="intent"][value="${intent}"]`)
    if (button?.form) button.form.requestSubmit(button)
  }

  function onPointerDown(event: ReactPointerEvent<HTMLDivElement>) {
    if (event.pointerType === 'mouse') return
    suppressClick.current = false
    swipe.current = { x: event.clientX, y: event.clientY, swiping: false, dx: 0 }
  }

  function onPointerMove(event: ReactPointerEvent<HTMLDivElement>) {
    const start = swipe.current
    if (!start) return
    const dx = event.clientX - start.x
    const dy = event.clientY - start.y
    if (!start.swiping) {
      if (Math.abs(dx) < 10 && Math.abs(dy) < 10) return
      if (Math.abs(dy) > Math.abs(dx)) {
        resetSwipe()
        return
      }
      start.swiping = true
    }
    start.dx = dx
    setDrag(dx)
  }

  function onPointerUp() {
    const start = swipe.current
    if (!start) return
    const { swiping, dx } = start
    resetSwipe()
    if (!swiping) return
    suppressClick.current = true
    if (dx >= 80) submit(item.bookmarked ? 'unbookmark' : 'bookmark')
    else if (dx <= -80) submit('dismiss')
  }

  return (
    <ItemCard
      id={id}
      title={title}
      href={`/${id}?opened${from ? `&from=${encodeURIComponent(from)}` : ''}`}
      linkOnClick={() => rememberStreamPlace(from)}
      behind={
        <>
          <span className="flex h-full flex-1 items-center gap-2 bg-success px-4">
            {item.bookmarked ? 'Remove bookmark' : 'Bookmark'}
          </span>
          <span className="flex h-full flex-1 items-center justify-end gap-2 bg-warn px-4">
            Dismiss
          </span>
        </>
      }
      cardProps={{
        onPointerDown,
        onPointerMove,
        onPointerUp,
        onPointerCancel: resetSwipe,
        onClickCapture: (event) => {
          if (!suppressClick.current) return
          suppressClick.current = false
          event.preventDefault()
          event.stopPropagation()
        },
        style: { transform: drag === 0 ? undefined : `translateX(${drag}px)`, touchAction: 'pan-y' }
      }}
      source={[item.source, showDate(item.publishedAt, timeZone)].filter(Boolean).join(' · ')}
      actions={
        <LiveForm
          fields={{ id, anchor: `item-${next ?? id}` }}
          className="flex items-center justify-end gap-2"
        >
          <BookmarkButton bookmarked={item.bookmarked} />
          <Button type="submit" name="intent" value="dismiss" variant="secondary">
            Dismiss
          </Button>
        </LiveForm>
      }
    >
      {summary && <p className="line-clamp-2 text-sm wrap-anywhere">{summary}</p>}
      {why && <p className="text-sm text-subtle">{why}</p>}
      {expires && <p className="text-sm font-medium">{expires}</p>}
    </ItemCard>
  )
}
