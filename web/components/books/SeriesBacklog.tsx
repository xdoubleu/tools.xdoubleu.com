import { LinkCard } from '@/components/ui/link-card'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { useSeriesList } from '@/hooks/useSeriesList'
import { SeriesState } from '@/lib/gen/books/v1/library_pb'
import { seriesBacklogLine, seriesHref } from '@/lib/books/series'

/** Wanted series as one row each, with the next volume to read. */
export default function SeriesBacklog() {
  const { data } = useSeriesList()
  const wanted = data?.filter((s) => s.state === SeriesState.WANTED) ?? []
  if (wanted.length === 0) return null

  return (
    <div className="mb-3" data-testid="series-backlog">
      <CollectionGrid>
        {wanted.map((s) => (
          <LinkCard key={s.name} href={seriesHref(s.name)} linkClassName="block">
            <p className="text-sm font-semibold leading-snug">{s.name}</p>
            <p className="text-xs text-muted">{seriesBacklogLine(s)}</p>
          </LinkCard>
        ))}
      </CollectionGrid>
    </div>
  )
}
