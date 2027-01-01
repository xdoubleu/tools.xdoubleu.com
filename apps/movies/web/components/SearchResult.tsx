import { Artwork } from '@/components/ui/artwork'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import type { Schemas } from '../lib/api.server'
import { mediaTypeLabel, posterUrl, releaseLabel, statusLabel } from '../lib/format'
import { keepPlaceSubmit } from '@platform/lib/keepPlace'

type SearchResultProps = { found: Schemas['Found']; today: string }

/** A title that the search found, with the buttons to put it on the list. */
export function SearchResult({ found, today }: SearchResultProps) {
  const { type, tmdbId, title, status } = found
  const id = `${type}-${tmdbId}`
  const release = releaseLabel(found.releaseDate ?? '', today)
  return (
    <GroupedListItem id={id} className="scroll-mt-4 py-3">
      <Artwork src={posterUrl(found.posterPath, 'w92')} title={title} size="md" />
      <div className="min-w-0 flex-1 basis-40">
        <p className="break-words font-medium">{title}</p>
        <p className="text-xs text-muted">
          {[mediaTypeLabel(type), release].filter(Boolean).join(' · ')}
        </p>
      </div>
      {status ? (
        <Badge variant="secondary">{statusLabel(status)}</Badge>
      ) : (
        <form
          method="post"
          className="flex flex-wrap gap-2"
          data-keep-place
          onSubmit={keepPlaceSubmit}
        >
          <Input type="hidden" name="type" value={type} readOnly />
          <Input type="hidden" name="tmdbId" value={tmdbId} readOnly />
          <Input type="hidden" name="anchor" value={id} readOnly />
          <Button type="submit" name="add" value="want" aria-label={`Want ${title}`}>
            Want
          </Button>
          <Button
            type="submit"
            name="add"
            value="watched"
            variant="secondary"
            aria-label={`Watched ${title} today`}
          >
            {type === 'series' ? 'Watched today' : 'Watched'}
          </Button>
          {/* Every season that is out gets the same date, so a series needs the choice. */}
          {type === 'series' && (
            <Button
              type="submit"
              name="add"
              value="long-ago"
              variant="secondary"
              aria-label={`Watched ${title} a while ago`}
            >
              A while ago
            </Button>
          )}
        </form>
      )}
    </GroupedListItem>
  )
}
