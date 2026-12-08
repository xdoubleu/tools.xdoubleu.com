import { useState } from 'react'
import type { SeriesEntry } from '@/lib/gen/books/v1/library_pb'
import { Artwork } from '@/components/ui/artwork'
import { FieldError } from '@/components/ui/field-error'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { LinkCard } from '@/components/ui/link-card'
import { useCreateBook } from '@/hooks/useBooks'
import { statusLabel } from '@/lib/books/bookShelves'
import { formatSeriesPosition } from '@/lib/books/series'

interface SeriesEntryRowProps {
  entry: SeriesEntry
  onAdded: () => void
}

/** One volume: a link to an owned book, or a missing one with an add action. */
export default function SeriesEntryRow({ entry, onAdded }: SeriesEntryRowProps) {
  const position = formatSeriesPosition(entry.position)
  const owned = entry.userBook
  if (owned?.book) {
    return (
      <LinkCard
        href={`/books/${owned.id}`}
        aria-label={owned.book.title}
        linkClassName="flex items-start gap-3"
      >
        <Artwork
          src={owned.book.coverUrl}
          title={owned.book.title}
          alt={owned.book.title}
          initials={2}
          size="md"
        />
        <div className="min-w-0 flex-1">
          {position && <p className="text-xs text-muted">{position}</p>}
          <h3 className="text-sm font-semibold leading-snug">{owned.book.title}</h3>
          <Badge variant={owned.status === 'read' ? 'success' : 'secondary'} className="mt-1">
            {statusLabel(owned.status)}
          </Badge>
        </div>
      </LinkCard>
    )
  }
  if (!entry.external) return null
  return <MissingEntry entry={entry} position={position} onAdded={onAdded} />
}

function MissingEntry({
  entry,
  position,
  onAdded
}: {
  entry: SeriesEntry
  position: string
  onAdded: () => void
}) {
  const ext = entry.external!
  const addBook = useCreateBook()
  const [adding, setAdding] = useState(false)
  const [error, setError] = useState(false)

  const handleAdd = async () => {
    setAdding(true)
    setError(false)
    try {
      await addBook({
        provider: ext.provider,
        providerId: ext.providerId,
        title: ext.title,
        author: ext.authors.join(', '),
        status: 'to-read',
        isbn13: ext.isbn13,
        coverUrl: ext.coverUrl,
        description: ext.description,
        seriesName: ext.seriesName,
        seriesPosition: ext.seriesPosition,
        seriesTotal: ext.seriesTotal
      })
      onAdded()
    } catch {
      setError(true)
    } finally {
      setAdding(false)
    }
  }

  const content = (
    <>
      <Artwork src={ext.coverUrl} title={ext.title} alt={ext.title} initials={2} size="md" />
      <div className="min-w-0 flex-1">
        {position && <p className="text-xs text-muted">{position}</p>}
        <h3 className="text-sm font-semibold leading-snug">{ext.title}</h3>
        {ext.authors.length > 0 && <p className="text-xs text-muted">{ext.authors.join(', ')}</p>}
        <Badge variant="warn" className="mt-1">
          Not in library
        </Badge>
      </div>
    </>
  )
  const actions = (
    <>
      <Button size="sm" variant="secondary" disabled={adding} onClick={handleAdd}>
        {adding ? 'Adding…' : `Add to ${statusLabel('to-read')}`}
      </Button>
      {error && <FieldError>Failed to add. Try again.</FieldError>}
    </>
  )

  // Without a provider id there is no external page to open.
  if (!ext.providerId) {
    return (
      <Card className="flex flex-col gap-3" data-testid="series-missing">
        <div className="flex items-start gap-3">{content}</div>
        <div className="flex flex-wrap items-center gap-2">{actions}</div>
      </Card>
    )
  }
  return (
    <LinkCard
      href={`/books/external/${ext.provider}/${ext.providerId}`}
      linkClassName="flex items-start gap-3"
      actions={actions}
    >
      <div data-testid="series-missing" className="contents">
        {content}
      </div>
    </LinkCard>
  )
}
