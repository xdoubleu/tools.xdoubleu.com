import type { ExternalBookResult } from '@/lib/gen/books/v1/library_pb'
import { Artwork } from '@/components/ui/artwork'
import { Badge } from '@/components/ui/badge'
import { ItemCard } from '@/components/ui/item-card'
import { AddSeriesButton } from '@/components/books/SeriesActions'
import { providerLabel } from '@/lib/books/bookShelves'

interface ExternalBookCardProps {
  book: ExternalBookResult
}

// Card for a not-in-library search result, linking to its external page.
// provider_id is the ISBN13; without one there's no detail page, so it's
// not clickable.
export default function ExternalBookCard({ book }: ExternalBookCardProps) {
  return (
    <ItemCard
      href={book.providerId ? `/books/external/${book.provider}/${book.providerId}` : undefined}
      title={book.title}
      artwork={
        <Artwork src={book.coverUrl} title={book.title} alt={book.title} initials={2} size="md" />
      }
      meta={<span className="block truncate">{book.authors.join(', ')}</span>}
      status={<Badge variant="secondary">{providerLabel(book.provider)}</Badge>}
      actions={book.seriesName ? <AddSeriesButton name={book.seriesName} /> : undefined}
    />
  )
}
