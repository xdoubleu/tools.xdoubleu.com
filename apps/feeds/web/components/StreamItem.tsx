import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { showDate } from '@platform/lib/times'
import { Button } from '@/components/ui/button'
import type { Schemas } from '../lib/api.server'
import { expiresLabel } from '../lib/expiry'
import { BookmarkButton } from './BookmarkButton'
import { ItemCard } from './ItemCard'

interface StreamItemProps {
  item: Schemas['StreamItem']
  /** The item after it, where the page lands once this one is gone. */
  next?: string
  timeZone: string
  now: number
}

export function StreamItem({ item, next, timeZone, now }: StreamItemProps) {
  const { id, title, summary, why } = item
  const expires = expiresLabel(item.expiresAt ?? '', now)
  return (
    <ItemCard
      id={id}
      title={title}
      href={`/${id}?opened`}
      source={[item.source, showDate(item.publishedAt, timeZone)].filter(Boolean).join(' · ')}
      actions={
        <KeepPlaceForm
          anchor={`item-${next ?? id}`}
          fields={{ id }}
          enhance="stream-region"
          className="flex items-center justify-end gap-2"
        >
          <BookmarkButton bookmarked={item.bookmarked} />
          <Button type="submit" name="intent" value="dismiss" variant="secondary">
            Dismiss
          </Button>
        </KeepPlaceForm>
      }
    >
      {summary && <p className="line-clamp-2 text-sm wrap-anywhere">{summary}</p>}
      {why && <p className="text-sm text-subtle">{why}</p>}
      {expires && <p className="text-sm font-medium">{expires}</p>}
    </ItemCard>
  )
}
