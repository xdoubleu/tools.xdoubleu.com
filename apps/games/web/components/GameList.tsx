import { Badge } from '@/components/ui/badge'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { ItemCard } from '@/components/ui/item-card'
import { ProgressBar } from '@/components/ui/progress-bar'
import { formatPercent } from '@/lib/format'
import type { Schemas } from '../lib/api.server'
import { hours } from '../lib/format'
import { gameHref } from '../lib/library'
import { FavouriteForm } from './FavouriteForm'
import { GameArt } from './GameArt'

type Game = Schemas['Game']

interface GameCardProps {
  game: Game
  from: string
  anchor: string
  eager: boolean
}

function GameCard({ game, from, anchor, eager }: GameCardProps) {
  const done = formatPercent(game.completion)
  return (
    <ItemCard
      href={gameHref(game.id, from)}
      title={game.name}
      artwork={<GameArt {...game} eager={eager} />}
      meta={
        <>
          {`${hours(game.playtime)} · ${done} complete`}
          {game.coOp && (
            <Badge variant="secondary" className="ml-2">
              Co-op
            </Badge>
          )}
        </>
      }
      status={
        <ProgressBar
          value={game.completion}
          aria-label={`${game.name} completion`}
          valueText={done}
        />
      }
      actions={<FavouriteForm {...game} anchor={anchor} />}
    />
  )
}

interface GameListProps {
  /** Names the list in the page, as a game can be in two of them. */
  id: string
  games: Game[]
  /** The address of the page, for the way back. */
  from: string
}

/** Games as cards. */
export function GameList({ id, games, from }: GameListProps) {
  return (
    <CollectionGrid columns={2}>
      {games.map((game, i) => (
        <div key={game.id} id={`${id}-${game.id}`} className="scroll-mt-4">
          <GameCard game={game} from={from} anchor={`${id}-${game.id}`} eager={i < 6} />
        </div>
      ))}
    </CollectionGrid>
  )
}
