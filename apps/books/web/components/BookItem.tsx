import type { ReactNode } from 'react'
import { Badge } from '@/components/ui/badge'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { ItemCard } from '@/components/ui/item-card'
import { RatingStars } from '@/components/ui/rating-stars'
import { statusLabel } from '../lib/bookShelves'
import type { Book } from '../lib/library'
import { Cover } from './Cover'

type BookItemProps = { entry: Book; details?: ReactNode }

/** A book in the library. */
export function BookItem({ entry, details }: BookItemProps) {
  const { id, book, status, rating, tags } = entry
  return (
    <ItemCard
      href={`/${id}`}
      title={book.title}
      artwork={<Cover title={book.title} src={book.cover} />}
      meta={<span className="block truncate">{book.authors.join(', ')}</span>}
      status={
        details ? undefined : (
          <span className="flex flex-wrap items-center gap-2">
            <Badge variant="secondary">{statusLabel(status)}</Badge>
            {rating && <RatingStars value={rating} />}
            {tags.includes('favourite') && (
              <span role="img" aria-label="Favourite" className="text-star">
                ♥
              </span>
            )}
          </span>
        )
      }
      details={details}
    />
  )
}

type BookGridProps = { books: Book[] }

export const BookGrid = ({ books }: BookGridProps) => (
  <CollectionGrid columns={2}>
    {books.map((entry) => (
      <BookItem key={entry.id} entry={entry} />
    ))}
  </CollectionGrid>
)
