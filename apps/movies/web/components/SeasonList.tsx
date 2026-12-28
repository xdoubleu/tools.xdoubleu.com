import { Badge } from '@/components/ui/badge'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { SectionHeading } from '@/components/ui/section-heading'
import { TogglePill } from '@/components/ui/toggle-pill'
import { formatDate } from '@/lib/dates'
import type { Schemas } from '../lib/api.server'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { WatchList } from './WatchList'

type Season = Schemas['Season']

const facts = ({ number, aired, airDate, episodes }: Season) =>
  [
    episodes > 0 && `${episodes} episodes`,
    aired ? airDate && formatDate(airDate) : 'Not aired yet',
    number === 0 && "doesn't count toward status"
  ]
    .filter(Boolean)
    .join(' · ')

type SeasonRowProps = { season: Season; isNew: boolean; timeZone: string }

function SeasonRow({ season, isNew, timeZone }: SeasonRowProps) {
  const { number, watches } = season
  const name = season.name || `Season ${number}`
  const watched = watches.length > 0
  const anchor = `season-${number}`
  return (
    <GroupedListItem id={anchor} className="block scroll-mt-4 py-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0">
          <h3 className="text-sm font-medium">
            {name}
            {isNew && (
              <Badge variant="warn" className="ml-2">
                New
              </Badge>
            )}
          </h3>
          <p className="text-xs text-muted">{facts(season)}</p>
        </div>
        <KeepPlaceForm anchor={anchor} fields={{ season: number }}>
          <TogglePill
            type="submit"
            name="intent"
            value={watched ? 'untick-season' : 'tick-season'}
            aria-label={`Watched ${name}`}
            label="Watched"
            active={watched}
            className="text-fg"
          />
        </KeepPlaceForm>
      </div>
      {watched && (
        <details>
          <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm sm:min-h-9">
            {`Watch dates (${watches.length})`}
          </summary>
          <WatchList anchor={anchor} watches={watches} season={number} timeZone={timeZone} />
        </details>
      )}
    </GroupedListItem>
  )
}

type SeasonListProps = { title: Schemas['Detail']; timeZone: string }

/** The seasons of a series to tick off, which moves the status of the series. */
export function SeasonList({ title: { status, seasons }, timeZone }: SeasonListProps) {
  if (seasons.length === 0) return null
  return (
    <section className="space-y-2">
      <SectionHeading level="eyebrow" as="h2">
        Seasons
      </SectionHeading>
      <GroupedList>
        {seasons.map((season) => (
          <SeasonRow
            key={season.number}
            season={season}
            isNew={
              status === 'watched' &&
              season.number > 0 &&
              season.aired &&
              season.watches.length === 0
            }
            timeZone={timeZone}
          />
        ))}
      </GroupedList>
    </section>
  )
}
