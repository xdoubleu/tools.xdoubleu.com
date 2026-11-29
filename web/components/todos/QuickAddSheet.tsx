import { useState, type FormEvent } from 'react'
import { useParsedQuickAdd, useTodoActions } from '@/hooks/useTodos'
import { formatDate } from '@/lib/dates'
import { priorityShortcut, splitQuickAdd } from '@/lib/todos/format'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/cn'

interface QuickAddSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  today: string
}

/** One-tap task entry; the parsed result shows live under the text. */
export default function QuickAddSheet({ open, onOpenChange, today }: QuickAddSheetProps) {
  const [text, setText] = useState('')
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  const { quickAdd } = useTodoActions()
  const { data: parsed } = useParsedQuickAdd(text, today)
  const blank = text.trim() === ''

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (blank) return
    setPending(true)
    setError('')
    try {
      await quickAdd(text.trim(), today)
      setText('')
      onOpenChange(false)
    } catch {
      setError('Could not add the task.')
    } finally {
      setPending(false)
    }
  }

  const chips =
    blank || !parsed
      ? []
      : [
          parsed.project && `#${parsed.project}`,
          ...parsed.labels.map((l) => `@${l}`),
          parsed.priority > 0 && priorityShortcut(parsed.priority),
          parsed.dueDate && `Due ${formatDate(parsed.dueDate)}`,
          parsed.deadline && `Deadline ${formatDate(parsed.deadline)}`,
          parsed.recur && `Repeats ${parsed.recur}`
        ].filter((c): c is string => typeof c === 'string' && c !== '')

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="space-y-3">
          <DialogHeader>
            <DialogTitle>Quick add</DialogTitle>
            <DialogClose />
          </DialogHeader>
          <DialogDescription>
            Try “Pay rent tomorrow #home @bills p1”. Use ! for a deadline.
          </DialogDescription>
          <Input
            autoFocus
            aria-label="Task"
            placeholder="What needs doing?"
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <div className="min-h-16 space-y-2" aria-live="polite">
            {!blank && (
              <p className="break-words text-sm">
                {splitQuickAdd(text).map((part, i) => (
                  <span key={i} className={cn(part.token && 'rounded bg-accent/10 text-accent')}>
                    {part.text}
                  </span>
                ))}
              </p>
            )}
            {chips.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {chips.map((chip) => (
                  <Badge key={chip}>{chip}</Badge>
                ))}
              </div>
            )}
            {parsed?.title && !blank && <p className="text-xs text-muted">Title: {parsed.title}</p>}
          </div>
          {error && <Alert tone="danger">{error}</Alert>}
          <DialogFooter>
            <Button type="submit" disabled={blank || pending}>
              {pending ? 'Adding…' : 'Add task'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
