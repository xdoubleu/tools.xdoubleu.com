import { showDate } from '@platform/lib/times'
import { LinkCard } from '@/components/ui/link-card'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { formatPercent } from '@/lib/format'
import type { Schemas } from '../lib/api.server'
import { hours } from '../lib/format'
import { gameHref } from '../lib/library'
import { GameArt } from './GameArt'

interface RecentGamesProps {
  games: Schemas['RecentGame'][]
  from: string
  timeZone: string
}

/** The games played last. */
export function RecentGames({ games, from, timeZone }: RecentGamesProps) {
  return (
    <section className="space-y-3">
      <SectionHeading>Recently active</SectionHeading>
      {games.length === 0 && <EmptyState placement="inline">No recently played games.</EmptyState>}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        {games.map((game) => (
          <LinkCard key={game.id} href={gameHref(game.id, from)} linkClassName="flex gap-3">
            <GameArt {...game} />
            <div className="min-w-0 flex-1 text-sm text-muted">
              <h3 className="truncate text-base font-semibold text-fg">{game.name}</h3>
              <p>{`${formatPercent(game.completion)} complete · ${hours(game.playtime)}`}</p>
              <p>{`Last played ${showDate(game.lastPlayedAt, timeZone)}`}</p>
            </div>
          </LinkCard>
        ))}
      </div>
    </section>
  )
}
