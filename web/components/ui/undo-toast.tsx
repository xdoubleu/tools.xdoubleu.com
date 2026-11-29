import { useEffect } from 'react'
import { Button } from '@/components/ui/button'

interface UndoToastProps {
  message: string
  onUndo: () => void
  onDismiss: () => void
  /** Milliseconds before it dismisses itself. */
  duration?: number
}

/**
 * Floating "done · Undo" confirmation above the tab bar. Announced politely; dismisses itself, and
 * a new message restarts the timer.
 */
function UndoToast({ message, onUndo, onDismiss, duration = 5000 }: UndoToastProps) {
  useEffect(() => {
    const timer = setTimeout(onDismiss, duration)
    return () => clearTimeout(timer)
  }, [message, duration, onDismiss])

  return (
    <div
      role="status"
      className="fixed inset-x-4 bottom-[calc(var(--tab-bar-height)+env(safe-area-inset-bottom)+5rem)] z-40 mx-auto flex max-w-sm items-center justify-between gap-3 rounded-xl bg-fg py-1 pr-1 pl-4 text-sm text-bg shadow-card lg:bottom-24"
    >
      <span className="min-w-0 truncate">{message}</span>
      <Button type="button" variant="ghost" size="sm" onClick={onUndo} className="text-bg">
        Undo
      </Button>
    </div>
  )
}

export { UndoToast }
export type { UndoToastProps }
