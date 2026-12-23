import { useState } from 'react'
import type { SeriesEntry } from '@/lib/gen/books/v1/library_pb'
import { Artwork } from '@/components/ui/artwork'
import { FieldError } from '@/components/ui/field-error'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ItemCard } from '@/components/ui/item-card'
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
      <ItemCard
        href={`/books/${owned.id}`}
        aria-label={owned.book.title}
        title={owned.book.title}
        artwork={
          <Artwork
            src={owned.book.coverUrl}
            title={owned.book.title}
            alt={owned.book.title}
            initials={2}
            size="md"
          />
        }
        meta={position ? <span className="block truncate">{position}</span> : undefined}
        status={
          <Badge variant={owned.status === 'read' ? 'success' : 'secondary'}>
            {statusLabel(owned.status)}
          </Badge>
        }
      />
    )
  }
  if (!entry.external) return null
  if (entry.coveredBy?.book) return <CoveredEntry entry={entry} position={position} />
  return <MissingEntry entry={entry} position={position} onAdded={onAdded} />
}

type CoveredEntryProps = { entry: SeriesEntry; position: string }

/** A Hardcover volume an owned omnibus already covers. */
function CoveredEntry({ entry, position }: CoveredEntryProps) {
  const ext = entry.external!
  const omnibus = entry.coveredBy!
  return (
    <div className="h-full" data-testid="series-covered">
      <ItemCard
        href={`/books/${omnibus.id}`}
        title={ext.title}
        artwork={
          <Artwork src={ext.coverUrl} title={ext.title} alt={ext.title} initials={2} size="md" />
        }
        meta={
          <>
            {position && <span className="block truncate">{position}</span>}
            <span className="block truncate text-xs">In {omnibus.book!.title}</span>
          </>
        }
        status={
          <Badge variant={omnibus.status === 'read' ? 'success' : 'secondary'}>
            {omnibus.status === 'read' ? 'Read in omnibus' : 'In omnibus'}
          </Badge>
        }
      />
    </div>
  )
}

type MissingEntryProps = {
  entry: SeriesEntry
  position: string
  onAdded: () => void
}

function MissingEntry({ entry, position, onAdded }: MissingEntryProps) {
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

  return (
    <div className="h-full" data-testid="series-missing">
      <ItemCard
        // Without a provider id there is no external page to open.
        href={ext.providerId ? `/books/external/${ext.provider}/${ext.providerId}` : undefined}
        title={ext.title}
        artwork={
          <Artwork src={ext.coverUrl} title={ext.title} alt={ext.title} initials={2} size="md" />
        }
        meta={
          position || ext.authors.length > 0 ? (
            <>
              {position && <span className="block truncate">{position}</span>}
              {ext.authors.length > 0 && (
                <span className="block truncate text-xs">{ext.authors.join(', ')}</span>
              )}
            </>
          ) : undefined
        }
        status={<Badge variant="warn">Not in library</Badge>}
        actions={
          <>
            <Button size="sm" variant="secondary" disabled={adding} onClick={handleAdd}>
              {adding ? 'Adding…' : `Add to ${statusLabel('to-read')}`}
            </Button>
            {error && <FieldError>Failed to add. Try again.</FieldError>}
          </>
        }
      />
    </div>
  )
}
