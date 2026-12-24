import { useState } from 'react'
import { mutate } from 'swr'
import { useSetGameCoOp } from '../hooks/useGames'
import type { Game } from '@/lib/gen/games/v1/games_pb'
import { TogglePill } from '@/components/ui/toggle-pill'
import { isGamesLibraryKey, swrKeys } from '@/lib/swrKeys'

type GameCoOpToggleProps = { game: Game }

// Optimistic flip with rollback, then revalidate game and library caches.
export default function GameCoOpToggle({ game }: GameCoOpToggleProps) {
  const [coOp, setCoOp] = useState(game.coOp)
  const setGameCoOp = useSetGameCoOp()

  const handleClick = async () => {
    const prev = coOp
    setCoOp(!prev)
    try {
      await setGameCoOp(game.id, !prev)
      mutate(swrKeys.game(game.id))
      mutate(isGamesLibraryKey)
    } catch {
      setCoOp(prev)
    }
  }

  return <TogglePill label="Co-op" active={coOp} onClick={() => void handleClick()} />
}
