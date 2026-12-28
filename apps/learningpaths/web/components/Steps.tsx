import { BookOpen, Circle, CircleCheck } from 'lucide-react'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/cn'
import type { Schemas } from '../lib/api.server'

type ItemProps = { item: Schemas['Item'] }

function Words({ item }: ItemProps) {
  return (
    <span className="min-w-0 flex-1 break-words">
      {item.type && (
        <span className="mr-2 text-xs uppercase tracking-wide text-muted">{item.type}</span>
      )}
      <span className={cn(item.completed && 'text-muted line-through')}>{item.description}</span>
    </span>
  )
}

/** How far the book of a step is; it completes the step, so there is nothing to tick. */
function BookState({ item }: ItemProps) {
  const book = item.linkedBook
  const read = book && book.progressPercent > 0 ? `, ${book.progressPercent}%` : ''
  return (
    <Badge className="max-w-full gap-1.5 break-words">
      <BookOpen aria-hidden className="size-3 shrink-0" />
      {book ? `${book.title}${read}` : 'Follows a book, whose progress isn’t known here'}
    </Badge>
  )
}

function Step({ item }: ItemProps) {
  const id = `item-${item.id}`
  if (item.linkedBookId) {
    return (
      <li id={id} className="flex flex-col items-start gap-1 py-3">
        <Words item={item} />
        <BookState item={item} />
      </li>
    )
  }
  const Icon = item.completed ? CircleCheck : Circle
  return (
    <li id={id}>
      <KeepPlaceForm anchor={id} fields={{ id: item.id }} className="flex items-center gap-1">
        <Button
          type="submit"
          name="intent"
          value={item.completed ? 'undone' : 'done'}
          variant="ghost"
          size="icon"
          aria-label={`${item.completed ? 'Mark not done' : 'Mark done'}: ${item.description}`}
          aria-pressed={item.completed}
          className="shrink-0"
        >
          <Icon
            aria-hidden
            className={cn('size-6', item.completed ? 'text-accent' : 'text-muted')}
          />
        </Button>
        <Words item={item} />
      </KeepPlaceForm>
    </li>
  )
}

type StepsProps = { items: Schemas['Item'][] }

export function Steps({ items }: StepsProps) {
  return (
    <ul className="divide-y divide-border">
      {items.map((item) => (
        <Step key={item.id} item={item} />
      ))}
    </ul>
  )
}
