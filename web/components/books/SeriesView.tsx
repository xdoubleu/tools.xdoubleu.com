import { useState } from 'react'
import { Artwork } from '@/components/ui/artwork'
import { Button } from '@/components/ui/button'
import { Collapsible } from '@/components/ui/collapsible'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { EmptyState } from '@/components/ui/states'
import { SectionHeading } from '@/components/ui/section-heading'
import { LinkCard } from '@/components/ui/link-card'
import { useSeriesActions } from '@/hooks/useSeriesList'
import type {
  LibraryResponse,
  SeriesSummary as SeriesSummaryMessage
} from '@/lib/gen/books/v1/library_pb'
import { flattenLibrary } from '@/lib/books/bookShelves'
import {
  buildSeriesSummaries,
  groupSeries,
  nextVolumeLabel,
  seriesHref,
  type GroupedSeries
} from '@/lib/books/series'
import { sectionSeries, seriesProgress } from '@/lib/books/seriesSections'

const COVERS = 3

/** Covers of the user's own volumes in a series, in position order. */
export function seriesCovers(library: LibraryResponse, name: string) {
  return flattenLibrary(library)
    .filter((ub) => ub.book?.seriesName === name)
    .sort((a, b) => (a.book?.seriesPosition ?? Infinity) - (b.book?.seriesPosition ?? Infinity))
    .flatMap((ub) => (ub.book ? [ub.book] : []))
    .slice(0, COVERS)
}

type SeriesCardProps = {
  series: GroupedSeries
  next: SeriesSummaryMessage['next']
  library: LibraryResponse
}

function SeriesCard({ series, next, library }: SeriesCardProps) {
  const actions = useSeriesActions()
  const [pending, setPending] = useState(false)
  const dropped = series.group === 'dropped'
  const toggle = async () => {
    setPending(true)
    try {
      await (dropped ? actions.undoDrop(series.name) : actions.drop(series.name))
    } finally {
      setPending(false)
    }
  }
  const covers = seriesCovers(library, series.name)
  return (
    <LinkCard
      href={seriesHref(series.name)}
      linkClassName="flex gap-3"
      actions={
        series.group === 'finished' ? undefined : (
          <Button size="sm" variant="secondary" disabled={pending} onClick={toggle}>
            {dropped ? 'Undo drop' : 'Drop'}
          </Button>
        )
      }
    >
      {covers.length > 0 && (
        <div className="flex shrink-0 -space-x-6">
          {covers.map((b) => (
            <Artwork key={b.id} src={b.coverUrl} title={b.title} size="sm" initials={2} />
          ))}
        </div>
      )}
      <div className="min-w-0">
        <p className="truncate text-sm font-semibold leading-snug">{series.name}</p>
        <p className="text-xs text-muted">{seriesProgress(series)}</p>
        {next && <p className="truncate text-xs text-muted">Next: {nextVolumeLabel(next)}</p>}
      </div>
    </LinkCard>
  )
}

type SeriesViewProps = {
  library: LibraryResponse
  listed: SeriesSummaryMessage[] | undefined
}

/** The user's series grouped In progress → Wanted → Finished → Dropped (collapsed). */
export default function SeriesView({ library, listed }: SeriesViewProps) {
  const grouped = groupSeries(listed ?? [], buildSeriesSummaries(library))
  if (grouped.length === 0) {
    return <EmptyState placement="inline">No series yet.</EmptyState>
  }
  const nextOf = new Map((listed ?? []).map((s) => [s.name, s.next]))
  return (
    <div className="flex flex-col gap-4" data-testid="series-view">
      {sectionSeries(grouped).map((section) => {
        const cards = (
          <CollectionGrid>
            {section.items.map((s) => (
              <SeriesCard key={s.name} series={s} next={nextOf.get(s.name)} library={library} />
            ))}
          </CollectionGrid>
        )
        if (section.id === 'dropped') {
          return (
            <Collapsible
              key={section.id}
              title={`${section.label} (${section.items.length})`}
              triggerClassName="py-1 text-xs font-medium uppercase tracking-wide text-muted"
              className="space-y-2"
            >
              {cards}
            </Collapsible>
          )
        }
        return (
          <section key={section.id} aria-label={`${section.label}`} className="space-y-2">
            <SectionHeading level="eyebrow">{section.label}</SectionHeading>
            {cards}
          </section>
        )
      })}
    </div>
  )
}
