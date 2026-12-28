import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { LinkCard } from '@/components/ui/link-card'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { seriesProgress, type SeriesSection } from '../lib/seriesSections'
import { placeLabel, seriesHref, type ListedSeries } from '../lib/volumes'
import { Cover } from './Cover'
import { Unfold } from './Unfold'

type SeriesCardProps = { series: ListedSeries }

/** How far someone is, or how many volumes wait. */
const progress = ({ state, read, total, incomplete }: ListedSeries) =>
  [
    state === 'wanted' && total > 0
      ? `${total} volumes`
      : `${seriesProgress({ read, total })} read`,
    ...(incomplete ? ['may miss volumes'] : [])
  ].join(' · ')

function SeriesCard({ series }: SeriesCardProps) {
  const { name, state, next, covers } = series
  const dropped = state === 'dropped'
  return (
    <LinkCard
      href={seriesHref(name)}
      linkClassName="flex gap-3"
      actions={
        state === 'finished' ? undefined : (
          <KeepPlaceForm anchor="" fields={{ series: name }}>
            <Button
              type="submit"
              name="intent"
              value={dropped ? 'undrop' : 'drop'}
              size="sm"
              variant="secondary"
              aria-label={dropped ? `Undo dropping ${name}` : `Drop ${name}`}
            >
              {dropped ? 'Undo' : 'Drop'}
            </Button>
          </KeepPlaceForm>
        )
      }
    >
      {covers.length > 0 && (
        <div className="flex shrink-0 -space-x-6">
          {covers.map(({ id, title, cover }) => (
            <Cover key={id} title={title} src={cover} size="sm" />
          ))}
        </div>
      )}
      <div className="min-w-0">
        <p className="truncate text-sm font-semibold leading-snug">{name}</p>
        <p className="text-xs text-muted">{progress(series)}</p>
        {next && (
          <p className="truncate text-xs text-muted">
            {`Next: ${`${placeLabel(next.position)} ${next.title}`.trim()}`}
          </p>
        )}
      </div>
    </LinkCard>
  )
}

type SeriesCardsProps = { sections: SeriesSection<ListedSeries>[] }

/** Someone's series by how far they are; the dropped ones folded away. */
export function SeriesCards({ sections }: SeriesCardsProps) {
  const shown = sections.filter(({ items }) => items.length > 0)
  if (shown.length === 0) return <EmptyState>No series yet.</EmptyState>
  return (
    <div className="space-y-6">
      {shown.map(({ id, label, items }) => {
        const title = `${label} (${items.length})`
        const cards = (
          <CollectionGrid>
            {items.map((series) => (
              <SeriesCard key={series.name} series={series} />
            ))}
          </CollectionGrid>
        )
        if (id === 'dropped') {
          return (
            <Unfold key={id} title={title}>
              {cards}
            </Unfold>
          )
        }
        return (
          <section key={id} className="space-y-3">
            <SectionHeading>{title}</SectionHeading>
            {cards}
          </section>
        )
      })}
    </div>
  )
}
