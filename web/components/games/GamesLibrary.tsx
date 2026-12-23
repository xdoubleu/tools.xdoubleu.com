import { useCallback, useState } from 'react'
import { mutate } from 'swr'
import { useCurrentHref, useRouter, useSearchParams } from '@/hooks/navigation'
import { useSeries, useSteam, useWishlist } from '@/hooks/useGames'
import { useSteamRefresh } from '@/lib/games/steamRefresh'
import type { Game } from '@/lib/gen/games/v1/games_pb'
import { Button } from '@/components/ui/button'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { Toolbar } from '@/components/ui/toolbar'
import GamesSeries from '@/components/games/GamesSeries'
import GamesWishlist from '@/components/games/GamesWishlist'
import { ShelfSidebar } from '@/components/ui/shelf-sidebar'
import { GameGroup } from '@/components/games/GameCards'
import { withFrom } from '@/lib/origin'
import { isGamesLibraryKey } from '@/lib/swrKeys'
import { formatDateTime } from '@/lib/dates'

const SHELVES = [
  'all',
  'wishlist',
  'series',
  'not-started',
  'in-progress',
  'done',
  'favourites'
] as const
type Shelf = (typeof SHELVES)[number]

const MODES = ['all', 'solo', 'co-op'] as const
type Mode = (typeof MODES)[number]

const isMode = (v: string | null): v is Mode => MODES.some((m) => m === v)

const isShelf = (v: string | null): v is Shelf => SHELVES.some((s) => s === v)

type CoOpFlag = { coOp: boolean }

type NamedGame = { name: string }

export default function GamesLibrary() {
  const current = useCurrentHref()
  const ownerGameHref = (game: Game) => withFrom(`/games/${game.id}`, current)
  const [search, setSearch] = useState('')
  const router = useRouter()
  const searchParams = useSearchParams()
  // The shelf lives in ?shelf= so reload and Back keep it.
  const param = searchParams.get('shelf')
  const shelf: Shelf = isShelf(param) ? param : 'all'
  const modeParam = searchParams.get('mode')
  const mode: Mode = isMode(modeParam) ? modeParam : 'all'
  const setParam = (key: 'shelf' | 'mode', value: string) => {
    const params = new URLSearchParams(searchParams)
    if (value === 'all') params.delete(key)
    else params.set(key, value)
    router.replace(`/games/library${params.size ? `?${params}` : ''}`)
  }
  const setShelf = (value: Shelf) => setParam('shelf', value)
  const setMode = (value: Mode) => setParam('mode', value)
  const matchesMode = (g: CoOpFlag) => mode === 'all' || g.coOp === (mode === 'co-op')
  const { data: wishlistData, error: wishlistError } = useWishlist()
  const { data: seriesData, error: seriesError } = useSeries()

  const { data: steamData, error: steamError, isLoading: steamLoading } = useSteam()

  const onSynced = useCallback(() => {
    void mutate(isGamesLibraryKey)
  }, [])
  const { isRefreshing, lastRefresh, refresh } = useSteamRefresh(onSynced)

  const steam = steamData?.steam

  const filterGames = <T extends NamedGame>(games: T[]) => {
    const q = search.trim().toLowerCase()
    if (!q) return games
    return games.filter((g) => g.name.toLowerCase().includes(q))
  }
  const filterOwned = (games: Game[]) => filterGames(games.filter(matchesMode))

  const inProgress = steam ? filterOwned(steam.inProgress) : []
  const notStarted = steam ? filterOwned(steam.notStarted) : []
  const completed = steam ? filterOwned(steam.completed) : []
  const favourites = [...inProgress, ...notStarted, ...completed].filter((g) => g.favourite)
  const wishlist = filterGames(wishlistData?.games ?? [])

  const labels: Record<Shelf, string> = {
    all: 'All',
    wishlist: 'Wishlist',
    series: 'Series',
    'not-started': 'Not started',
    'in-progress': 'In progress',
    done: 'Done',
    favourites: 'Favourites'
  }
  // Counts ignore the search so they stay stable while typing.
  const owned = steam
    ? [...steam.inProgress, ...steam.notStarted, ...steam.completed].filter(matchesMode)
    : []
  const counts: Record<Shelf, number> = {
    all: owned.length,
    wishlist: wishlistData?.games.length ?? 0,
    series: seriesData?.series.length ?? 0,
    'not-started': steam?.notStarted.filter(matchesMode).length ?? 0,
    'in-progress': steam?.inProgress.filter(matchesMode).length ?? 0,
    done: steam?.completed.filter(matchesMode).length ?? 0,
    favourites: owned.filter((g) => g.favourite).length
  }
  const groups = [
    { shelf: 'favourites', title: 'Favourites', games: favourites },
    { shelf: 'in-progress', title: 'In progress', games: inProgress },
    { shelf: 'not-started', title: 'Not started', games: notStarted },
    { shelf: 'done', title: 'Completed', games: completed }
  ]
  const onWishlist = shelf === 'wishlist'
  const onSeries = shelf === 'series'
  const visible = groups.filter((g) => shelf === 'all' || g.shelf === shelf)

  return (
    <section>
      <Toolbar
        aria-label="Filter games"
        search={
          <>
            <Label htmlFor="games-library-search" className="sr-only">
              Search games
            </Label>
            <Input
              id="games-library-search"
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search games…"
            />
          </>
        }
        trailing={
          <>
            {lastRefresh && !isRefreshing && (
              <span className="text-xs">Last: {formatDateTime(lastRefresh)}</span>
            )}
            <Button variant="secondary" onClick={refresh} disabled={isRefreshing}>
              {isRefreshing ? 'Refreshing…' : 'Refresh'}
            </Button>
          </>
        }
      >
        <SegmentedTabs
          aria-label="Play mode"
          value={mode}
          onChange={setMode}
          options={[
            { value: 'all', label: 'All' },
            { value: 'solo', label: 'Solo' },
            { value: 'co-op', label: 'Co-op' }
          ]}
        />
      </Toolbar>

      <div className="flex flex-col md:flex-row gap-6">
        <ShelfSidebar
          shelves={SHELVES.map((s) => ({ id: s, label: labels[s], count: counts[s] }))}
          selectedShelfId={shelf}
          selectedTag={null}
          onSelectShelf={(id) => setShelf(SHELVES.find((s) => s === id) ?? 'all')}
          onSelectTag={() => {}}
        />
        <div className="flex-1 min-w-0">
          {(shelf === 'all' || onWishlist) && wishlistError && (
            <ErrorState what="Steam wishlist" placement="page" />
          )}
          {!onWishlist && !onSeries && steamLoading && (
            <LoadingState label="Steam library" placement="page" />
          )}
          {!onWishlist && !onSeries && steamError && (
            <ErrorState what="Steam data" placement="page" />
          )}
          {!onWishlist && !onSeries && steam && (
            <>
              <p className="mb-4 text-muted text-sm">
                Total backlog: {steam.totalBacklog} games &mdash; Current rate: {steam.currentRate}
                &mdash; Real rate: {steam.realRate}
              </p>
              {visible.map((g) => (
                <GameGroup
                  key={g.shelf}
                  title={g.title}
                  games={g.games}
                  hrefFor={ownerGameHref}
                  showFavourite
                />
              ))}
              {visible.every((g) => g.games.length === 0) &&
                (shelf !== 'all' || wishlist.length === 0) && (
                  <EmptyState placement="page">
                    {search.trim() ? 'No games match your search.' : 'No games on this shelf.'}
                  </EmptyState>
                )}
            </>
          )}
          {onSeries &&
            (seriesError ? (
              <ErrorState what="game series" placement="page" />
            ) : (
              <GamesSeries series={filterGames(seriesData?.series ?? [])} hrefFor={ownerGameHref} />
            ))}
          {(shelf === 'all' || onWishlist) && !wishlistError && (
            <GamesWishlist games={wishlist} showEmpty={onWishlist} />
          )}
        </div>
      </div>
    </section>
  )
}
