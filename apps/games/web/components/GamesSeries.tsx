import type { Game, Series } from '@/lib/gen/games/v1/games_pb'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { EmptyState } from '@/components/ui/states'
import { Link } from '@/components/ui/link'
import { ProgressBar } from '@/components/ui/progress-bar'
import { formatPercent } from '@/lib/format'

type GamesSeriesProps = {
  series: Series[]
  hrefFor: (game: Game) => string
}

/** Owned games grouped by the series they belong to, each in series order. */
export default function GamesSeries({ series, hrefFor }: GamesSeriesProps) {
  if (series.length === 0) {
    return <EmptyState placement="page">No series yet.</EmptyState>
  }
  return (
    <div className="grid grid-cols-1 gap-3 lg:grid-cols-2" data-testid="games-series">
      {series.map((s) => (
        <Card key={s.qid} className="flex flex-col gap-3">
          <div>
            <h3 className="break-words font-semibold">{s.name}</h3>
            <p className="text-xs text-muted">
              {s.playedCount} of {s.games.length} played &middot; {s.completedCount} completed
              &middot; {formatPercent(s.completionRate)} complete
            </p>
          </div>
          <ProgressBar
            value={Number(s.completionRate)}
            aria-label={`${s.name} completion`}
            valueText={formatPercent(s.completionRate)}
          />
          <ol className="space-y-1 text-sm">
            {s.games.map(({ game, position, played }) =>
              game ? (
                <li key={game.id} className="flex items-center gap-2">
                  <span className="w-6 shrink-0 text-right text-muted">{position}</span>
                  <Link href={hrefFor(game)} className="min-w-0 flex-1 truncate">
                    {game.name}
                  </Link>
                  <Badge variant={played ? 'success' : 'secondary'}>
                    {played ? formatPercent(game.completionRate) : 'Unplayed'}
                  </Badge>
                </li>
              ) : null
            )}
          </ol>
        </Card>
      ))}
    </div>
  )
}
