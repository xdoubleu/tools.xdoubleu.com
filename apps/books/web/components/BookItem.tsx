import type { ReactNode } from 'react'
import { LiveForm } from '@platform/components/LiveForm'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { ItemCard } from '@/components/ui/item-card'
import { ProgressBar } from '@/components/ui/progress-bar'
import { RatingStars } from '@/components/ui/rating-stars'
import { displayTags, statusLabel } from '../lib/bookShelves'
import type { Book } from '../lib/library'
import { percentOf, progressText } from '../lib/progress'
import { seriesLabel } from '../lib/volumes'
import { Cover } from './Cover'

type FavouriteFormProps = { entry: Book }

const FavouriteForm = ({ entry }: FavouriteFormProps) => {
  const { book, status, rating } = entry
  const favourite = entry.tags.includes('favourite')
  return (
    <LiveForm
      fields={{
        intent: 'status',
        book: book.id,
        status,
        rating: String(rating ?? 0)
      }}
    >
      <Button
        type="submit"
        name="favourite"
        value={favourite ? '' : '1'}
        variant="ghost"
        size="iconSm"
        aria-label={favourite ? 'Remove from favourites' : 'Add to favourites'}
        aria-pressed={favourite}
        className={favourite ? 'text-star' : 'text-muted'}
      >
        {favourite ? '♥' : '♡'}
      </Button>
    </LiveForm>
  )
}

interface BookItemProps {
  entry: Book
  details?: ReactNode
  /** Cards that are only for choosing or comparing a book leave the heart out. */
  allowFavourite?: boolean
}

/** A book in the library. */
export function BookItem({ entry, details, allowFavourite = true }: BookItemProps) {
  const { id, book, status, rating, tags } = entry
  const shownTags = displayTags(tags)
  const reading = status === 'currently-reading'
  return (
    <ItemCard
      href={`/${id}`}
      title={book.title}
      artwork={<Cover title={book.title} src={book.cover} />}
      meta={
        <>
          <span className="block truncate">{book.authors.join(', ')}</span>
          {book.series && <span className="block truncate">{seriesLabel(book.series)}</span>}
        </>
      }
      status={
        <div className="space-y-1">
          {!details && (
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="secondary">{statusLabel(status)}</Badge>
              {rating !== undefined && rating > 0 && <RatingStars value={rating} />}
              {reading && <span className="text-xs text-muted">{progressText(entry)}</span>}
            </div>
          )}
          {!details && reading && (
            <ProgressBar
              value={percentOf(entry)}
              aria-label={`Progress in ${book.title}`}
              valueText={progressText(entry)}
              className="h-1.5"
            />
          )}
          {shownTags.length > 0 && (
            <span className="block truncate text-xs text-muted">{shownTags.join(', ')}</span>
          )}
        </div>
      }
      actions={allowFavourite ? <FavouriteForm entry={entry} /> : undefined}
      details={details}
    />
  )
}

type BookGridProps = { books: Book[]; allowFavourite?: boolean }

export const BookGrid = ({ books, allowFavourite = true }: BookGridProps) => (
  <CollectionGrid columns={2}>
    {books.map((entry) => (
      <BookItem key={entry.id} entry={entry} allowFavourite={allowFavourite} />
    ))}
  </CollectionGrid>
)
