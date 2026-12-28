import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { Link } from '@/components/ui/link'
import { ProgressBar } from '@/components/ui/progress-bar'
import { SectionHeading } from '@/components/ui/section-heading'
import { formatPercent } from '@/lib/format'
import type { Schemas } from '../lib/api.server'
import { gameHref } from '../lib/library'

type SeriesProps = { series: Schemas['Series']; from: string }

function SeriesCard({ series, from }: SeriesProps) {
  const { name, games, played, completed, completion } = series
  const done = formatPercent(completion)
  return (
    <Card className="flex flex-col gap-3">
      <div>
        <SectionHeading className="break-words text-base">{name}</SectionHeading>
        <p className="text-xs text-muted">
          {`${played} of ${games.length} played · ${completed} completed · ${done} complete`}
        </p>
      </div>
      <ProgressBar value={completion} aria-label={`${name} completion`} valueText={done} />
      <ol className="text-sm">
        {games.map((game) => (
          <li key={game.id} className="flex items-center gap-2">
            <span className="w-6 shrink-0 text-right text-muted">{game.position}</span>
            <Link
              href={gameHref(game.id, from)}
              className="inline-flex min-h-11 min-w-0 flex-1 items-center"
            >
              <span className="truncate">{game.name}</span>
            </Link>
            <Badge variant={game.played ? 'success' : 'secondary'}>
              {game.played ? formatPercent(game.completion) : 'Unplayed'}
            </Badge>
          </li>
        ))}
      </ol>
    </Card>
  )
}

type SeriesCardsProps = { series: Schemas['Series'][]; from: string }

/** Owned games by the series they belong to, each in order. */
export function SeriesCards({ series, from }: SeriesCardsProps) {
  return (
    <div className="mb-6 grid grid-cols-1 gap-3 sm:grid-cols-2">
      {series.map((one) => (
        <SeriesCard key={one.id} series={one} from={from} />
      ))}
    </div>
  )
}
