import { useCallback } from 'react'
import { useCurrentHref, useRouter } from '@/hooks/navigation'
import { Link } from '@/components/ui/link'
import { mutate } from 'swr'
import { useSteam, useSteamProgress, useRecentlyActiveGames } from '@/hooks/useGames'
import { useSteamRefresh } from '@/lib/games/steamRefresh'
import GamesSearch from '@/components/games/GamesSearch'
import GamesDashboardView from '@/components/dashboard/GamesDashboardView'
import DashboardShareButton from '@/components/dashboard/DashboardShareButton'
import { Button } from '@/components/ui/button'
import { ErrorState, LoadingState } from '@/components/ui/states'
import { useDashboardChartState } from '@/hooks/useDashboardChartState'
import { withFrom } from '@/lib/origin'
import { isGamesLibraryKey, swrKeys } from '@/lib/swrKeys'
import { formatDateTime } from '@/lib/dates'

export default function GamesDashboard() {
  const router = useRouter()
  const current = useCurrentHref()
  const chart = useDashboardChartState<'progress' | 'distribution'>('distribution')

  const { data: steamData, error: steamError, isLoading: steamLoading } = useSteam()
  const { data: progressData, isLoading: progressLoading } = useSteamProgress(
    chart.start,
    chart.end
  )
  const { data: recentData } = useRecentlyActiveGames()

  const onSynced = useCallback(() => {
    void mutate(isGamesLibraryKey)
    void mutate(swrKeys.gamesRecent)
  }, [])
  const { isRefreshing, lastRefresh, refresh } = useSteamRefresh(onSynced)

  const steam = steamData?.steam
  const progressSteam = progressData?.steam
  const progressChartData =
    progressSteam?.labels?.map((label, idx) => ({
      label,
      value: parseFloat(progressSteam.values?.[idx] ?? '0')
    })) ?? []

  if (steamLoading && !steam) return <LoadingState label="dashboard" />
  if (steamError && !steam) return <ErrorState what="Steam data" />
  if (!steam) return null

  return (
    <GamesDashboardView
      steam={steam}
      recentGames={recentData?.games ?? []}
      gameHref={(g) => withFrom(`/games/${g.id}`, current)}
      chart={chart}
      progressChartData={progressChartData}
      progressLoading={progressLoading}
      onBucketClick={(bucket) => router.push(`/games/distribution/${bucket}`)}
      favouritesHref="/games/library"
      actions={
        <>
          <GamesSearch className="basis-full sm:mr-auto sm:max-w-xs sm:flex-1 sm:basis-auto" />
          {lastRefresh && (
            <span className="text-xs text-muted">Last: {formatDateTime(lastRefresh)}</span>
          )}
          <Button variant="secondary" onClick={refresh} disabled={isRefreshing}>
            {isRefreshing ? 'Refreshing…' : 'Refresh'}
          </Button>
          <DashboardShareButton kind="games" />
          <Button asChild variant="secondary">
            <Link href="/games/library">Browse full library</Link>
          </Button>
        </>
      }
    />
  )
}
