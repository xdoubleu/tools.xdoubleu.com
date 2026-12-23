import { useRef, useState, type MouseEvent, type PointerEvent, type ReactNode } from 'react'
import { X } from 'lucide-react'
import { cn } from '@/lib/cn'

/** Travel before a touch counts as a horizontal swipe rather than a tap or scroll. */
const SLOP = 10
/** Horizontal travel that dismisses. */
const THRESHOLD = 96

interface SwipeCardProps {
  children: ReactNode
  /** Called when swiped past the threshold in either direction. */
  onSwipe: () => void
}

type SwipeStart = { x: number; y: number; swiping: boolean }

/** Dismisses on a horizontal swipe. Touch and pen only; buttons cover the mouse. */
export default function SwipeCard({ children, onSwipe }: SwipeCardProps) {
  const [dx, setDx] = useState(0)
  const start = useRef<SwipeStart | null>(null)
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
    const dismiss = swiping && Math.abs(dx) >= THRESHOLD
    suppressClick.current = swiping
    end()
    if (dismiss) onSwipe()
  }

  const swallowClick = (e: MouseEvent) => {
    if (!suppressClick.current) return
    suppressClick.current = false
    e.preventDefault()
    e.stopPropagation()
  }

  return (
    <div className="relative overflow-hidden rounded-xl">
      <div
        aria-hidden
        className="absolute inset-0 flex items-center justify-between bg-accent px-4 text-sm font-medium text-white"
      >
        <X className="size-4" />
        <X className="size-4" />
      </div>
      <div
        data-testid="swipe-surface"
        onPointerDown={onDown}
        onPointerMove={onMove}
        onPointerUp={onUp}
        onPointerCancel={end}
        onClickCapture={swallowClick}
        style={{ transform: dx === 0 ? undefined : `translateX(${dx}px)` }}
        className={cn(
          'relative touch-pan-y',
          dx === 0 &&
            'transition-transform duration-settle ease-spring motion-reduce:transition-none'
        )}
      >
        {children}
      </div>
    </div>
  )
}
