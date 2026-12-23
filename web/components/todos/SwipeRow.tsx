import {
  useEffect,
  useRef,
  useState,
  type MouseEvent,
  type PointerEvent,
  type ReactNode
} from 'react'
import { Check, CalendarClock } from 'lucide-react'
import { swipeAction, type SwipeAction } from '@/lib/todos/format'
import { GroupedListItem } from '@/components/ui/grouped-list'
import { cn } from '@/lib/cn'

/** Travel before a touch counts as a horizontal swipe rather than a tap or scroll. */
const SLOP = 10

interface SwipeRowProps {
  children: ReactNode
  /** Revealed when swiping right. */
  completeLabel: string
  /** Revealed when swiping left. */
  rescheduleLabel: string
  onSwipe: (action: NonNullable<SwipeAction>) => void
  /** Keyboard selection: outlined and scrolled into view. */
  selected?: boolean
}

type SwipeStart = { x: number; y: number; swiping: boolean }

/**
 * A list row that completes on a right swipe and reschedules on a left one. Touch and pen only;
 * the row's own controls stay the way to do the same with a mouse or keyboard.
 */
export default function SwipeRow({
  children,
  completeLabel,
  rescheduleLabel,
  onSwipe,
  selected = false
}: SwipeRowProps) {
  const item = useRef<HTMLLIElement>(null)
  useEffect(() => {
    if (selected) item.current?.scrollIntoView?.({ block: 'nearest' })
  }, [selected])
  const [dx, setDx] = useState(0)
  const start = useRef<SwipeStart | null>(null)
  // A swipe ends where it began, so the browser can still fire a click on the row: swallow that one.
  const suppressClick = useRef(false)

  const end = () => {
    start.current = null
    setDx(0)
  }

  const onDown = (e: PointerEvent) => {
    if (e.pointerType === 'mouse') return
    suppressClick.current = false
    start.current = { x: e.clientX, y: e.clientY, swiping: false }
  }

  const onMove = (e: PointerEvent) => {
    const s = start.current
    if (!s) return
    const moveX = e.clientX - s.x
    if (!s.swiping) {
      const moveY = e.clientY - s.y
      if (Math.abs(moveX) < SLOP && Math.abs(moveY) < SLOP) return
      if (Math.abs(moveY) > Math.abs(moveX)) return end()
      s.swiping = true
    }
    setDx(moveX)
  }

  const onUp = () => {
    const swiping = start.current?.swiping ?? false
    const action = swiping ? swipeAction(dx) : null
    suppressClick.current = swiping
    end()
    if (action) onSwipe(action)
  }

  const swallowClick = (e: MouseEvent) => {
    if (!suppressClick.current) return
    suppressClick.current = false
    e.preventDefault()
    e.stopPropagation()
  }

  const action = swipeAction(dx)
  return (
    <GroupedListItem
      ref={item}
      aria-current={selected || undefined}
      className={cn(
        'relative flex-nowrap overflow-hidden p-0',
        selected && 'ring-2 ring-inset ring-accent'
      )}
    >
      <div
        aria-hidden
        className={cn(
          'absolute inset-0 flex items-center justify-between px-4 text-sm font-medium text-white',
          dx > 0 ? 'bg-success' : 'bg-accent'
        )}
      >
        <span className="flex items-center gap-2">
          <Check className="size-4" />
          {completeLabel}
        </span>
        <span className="flex items-center gap-2">
          {rescheduleLabel}
          <CalendarClock className="size-4" />
        </span>
      </div>
      <div
        data-swipe={action ?? undefined}
        onPointerDown={onDown}
        onPointerMove={onMove}
        onPointerUp={onUp}
        onPointerCancel={end}
        onClickCapture={swallowClick}
        style={{ transform: dx === 0 ? undefined : `translateX(${dx}px)` }}
        className={cn(
          'relative flex min-w-0 flex-1 touch-pan-y items-center gap-1 bg-card py-0 pl-1',
          dx === 0 &&
            'transition-transform duration-settle ease-spring motion-reduce:transition-none'
        )}
      >
        {children}
      </div>
    </GroupedListItem>
  )
}
