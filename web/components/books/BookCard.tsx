import { useId, useState } from 'react'
import { Link } from '@/components/ui/link'
import type { UserBook } from '@/lib/gen/books/v1/library_pb'
import { Artwork } from '@/components/ui/artwork'
import BookProgressEditor from '@/components/books/BookProgressEditor'
import BookRatingStars from '@/components/books/BookRatingStars'
import BookFavouriteButton from '@/components/books/BookFavouriteButton'
import BookOwnershipToggles from '@/components/books/BookOwnershipToggles'
import BookDescription from '@/components/books/BookDescription'
import OfflineBookBadge from '@/components/books/OfflineBookBadge'
import ReadSuggestionBadge from '@/components/books/ReadSuggestionBadge'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ItemCard } from '@/components/ui/item-card'
import { displayTags } from '@/lib/books/bookShelves'
import { seriesLabel } from '@/lib/books/series'
import { readerFormats } from '@/lib/books/readerSettings'

interface BookCardProps {
  /** Above the fold: load the cover now. */
  eager?: boolean
  userBook: UserBook
  onSaved?: () => void
  /** Carried into the detail link so the breadcrumb can restore it. */
  query?: string
  /** Adds a button that expands the description inside the card. */
  showDescriptionToggle?: boolean
}

export default function BookCard({
  userBook,
  eager = false,
  onSaved,
  query,
  showDescriptionToggle = false
}: BookCardProps) {
  const [descriptionOpen, setDescriptionOpen] = useState(false)
  const descriptionId = useId()
  const book = userBook.book
  if (!book) return null

  const isRead = userBook.status === 'read'
  const isReading = userBook.status === 'currently-reading'
  const href = query
    ? `/books/${userBook.id}?q=${encodeURIComponent(query)}`
    : `/books/${userBook.id}`
  const tags = displayTags(userBook.tags)
  const canPeek = showDescriptionToggle && book.description !== ''
  const canRead = readerFormats(userBook.formats).length > 0

  return (
    <ItemCard
      href={href}
      aria-label={book.title}
      title={book.title}
      artwork={
        <div className="shrink-0">
          <Artwork
            src={book.coverUrl}
            title={book.title}
            alt={book.title}
            initials={2}
            size="md"
            eager={eager}
          />
        </div>
      }
      meta={
        <>
          {book.authors.join(', ')}
          {book.seriesName && (
            <span className="block truncate text-xs" data-testid="book-series">
              {seriesLabel(book)}
            </span>
          )}
        </>
      }
      status={
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="secondary" className="capitalize">
            {userBook.status.replace(/-/g, ' ')}
          </Badge>
          {userBook.tags.includes('own-bol') && <Badge variant="secondary">Kobo store</Badge>}
          <OfflineBookBadge bookId={userBook.bookId} />
          <ReadSuggestionBadge userBook={userBook} />
          {tags.length > 0 && (
            <span className="min-w-0 truncate text-xs text-muted">{tags.join(', ')}</span>
          )}
        </div>
      }
      details={
        <>
          {canRead && (
            <Button asChild variant="default" className="w-full" size="sm">
              <Link href={`/books/${userBook.id}/read`}>
                {isReading ? 'Continue reading' : 'Read'}
              </Link>
            </Button>
          )}
          {isRead && (
            <div className="flex items-center gap-2">
              <BookRatingStars userBook={userBook} readOnly />
              <BookFavouriteButton userBook={userBook} onSaved={onSaved} />
            </div>
          )}
          <BookOwnershipToggles userBook={userBook} onSaved={onSaved} hideLabel />
          {isReading && <BookProgressEditor userBook={userBook} onSaved={onSaved} />}
          {canPeek && (
            <>
              <p className="text-sm">
                <Button
                  type="button"
                  variant="link"
                  aria-expanded={descriptionOpen}
                  aria-controls={descriptionId}
                  onClick={() => setDescriptionOpen((open) => !open)}
                >
                  {descriptionOpen ? 'Hide description' : 'Show description'}
                </Button>
              </p>
              {descriptionOpen && (
                <BookDescription id={descriptionId} description={book.description} />
              )}
            </>
          )}
        </>
      }
    />
  )
}
