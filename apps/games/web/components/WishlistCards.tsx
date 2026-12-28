import { Card } from '@/components/ui/card'
import type { Schemas } from '../lib/api.server'
import { GameArt } from './GameArt'

type WishlistCardsProps = { games: Schemas['WishlistGame'][] }

/** Games on the Steam wishlist; each leads to its page in the store. */
export function WishlistCards({ games }: WishlistCardsProps) {
  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
      {games.map((game) => (
        <Card key={game.id} className="relative flex gap-3">
          <GameArt {...game} />
          <h3 className="min-w-0 flex-1 break-words font-semibold">
            <a
              href={`https://store.steampowered.com/app/${game.id}`}
              target="_blank"
              rel="noopener noreferrer"
              className="after:absolute after:inset-0"
            >
              {game.name}
            </a>
          </h3>
        </Card>
      ))}
    </div>
  )
}
