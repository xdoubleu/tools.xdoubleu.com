import { useId, useState } from 'react'
import { Link } from '@/components/ui/link'
import { useSteam } from '../hooks/useGames'
import { useCurrentHref } from '@/hooks/navigation'
import { withFrom } from '@/lib/origin'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/cn'

const MAX_RESULTS = 5

interface GamesSearchProps {
  className?: string
}

export default function GamesSearch({ className }: GamesSearchProps) {
  const [query, setQuery] = useState('')
  const inputId = useId()
  const { data } = useSteam()
  const current = useCurrentHref()

  const steam = data?.steam
  const q = query.trim().toLowerCase()

  const results =
    q && steam
      ? [...(steam.notStarted ?? []), ...(steam.inProgress ?? []), ...(steam.completed ?? [])]
          .filter((g) => g.name.toLowerCase().includes(q))
          .slice(0, MAX_RESULTS)
      : []

  return (
    <div className={cn('relative', className)}>
      <Label htmlFor={inputId} className="sr-only">
        Search games
      </Label>
      <Input
        id={inputId}
        type="search"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        placeholder="Search games…"
      />
      {results.length > 0 && (
        <Card
          padding="none"
          className="absolute z-10 mt-1 max-h-48 w-full overflow-y-auto shadow-elevated"
        >
          <ul>
            {results.map((game) => (
              <li key={game.id}>
                <Link
                  href={withFrom(`/games/${game.id}`, current)}
                  onClick={() => setQuery('')}
                  className={cn(
                    'flex min-h-11 w-full items-center gap-2 rounded-lg px-4 py-2 text-left text-sm text-fg sm:min-h-0',
                    'transition-colors hover:bg-hover active:bg-hover',
                    'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent'
                  )}
                >
                  {game.name}
                </Link>
              </li>
            ))}
          </ul>
        </Card>
      )}
    </div>
  )
}
