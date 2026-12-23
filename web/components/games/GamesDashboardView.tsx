import type { ReactNode } from 'react'
import type { RecentGame, SteamResponse } from '@/lib/gen/games/v1/games_pb'
import { Artwork } from '@/components/ui/artwork'
import { StatTile } from '@/components/ui/stat'
import { headerFallback } from '@/lib/games/artwork'
import SteamDistributionChart from '@/components/games/SteamDistributionChart'
import SteamProgressChart from '@/components/games/SteamProgressChart'
import { DateRangeFields } from '@/components/ui/date-range-fields'
import { SectionHeading } from '@/components/ui/section-heading'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { EmptyState, LoadingState } from '@/components/ui/states'
import { LinkCard } from '@/components/ui/link-card'
import { formatDate } from '@/lib/dates'
import type { DashboardChartState } from '@/hooks/useDashboardChartState'
import { formatPercent } from '@/lib/format'

type RecentGameCardProps = { game: RecentGame; href: string }

function RecentGameCard({ game, href }: RecentGameCardProps) {
  return (
    <LinkCard href={href} linkClassName="flex gap-3">
      <Artwork
        src={game.imageUrl}
        fallbackSrc={headerFallback(game.imageUrl, game.headerUrl)}
        title={game.name}
        size="wide"
      />
      <div className="min-w-0 flex-1">
        <h3 className="font-semibold truncate">{game.name}</h3>
        <p className="text-sm text-muted">Completion: {formatPercent(game.completionRate)}</p>
        <p className="text-sm text-muted">
          Last played {formatDate(game.lastPlayedAt)} &mdash; {Math.round(game.playtime / 60)} hrs
        </p>
      </div>
    </LinkCard>
  )
}

type ProgressChartPoint = { label: string; value: number }

type GamesDashboardViewProps = {
  steam: SteamResponse
  recentGames: RecentGame[]
  gameHref: (g: RecentGame) => string
  chart: DashboardChartState<'progress' | 'distribution'>
  progressChartData: ProgressChartPoint[]
  progressLoading?: boolean
  onBucketClick?: (bucket: number) => void
  favouritesHref?: string
  actions: ReactNode
}

/**
 * Games stats view: progress, distribution and the recently active games.
 * Mutating actions are passed in so the page owns them.
 */
export default function GamesDashboardView({
  steam,
  recentGames,
  gameHref,
  chart,
  progressChartData,
  progressLoading,
  onBucketClick,
  favouritesHref,
  actions
}: GamesDashboardViewProps) {
  const { view, setView, start, setStart, end, setEnd } = chart
  const favouritesCount = [...steam.inProgress, ...steam.notStarted, ...steam.completed].filter(
    (g) => g.favourite
  ).length

  return (
    <section className="flex flex-col gap-3 lg:h-full lg:min-h-0">
      <div className="flex flex-wrap items-center justify-end gap-2">{actions}</div>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        <StatTile label="Total backlog" value={steam.totalBacklog} />
        <StatTile label="Current rate" value={formatPercent(steam.currentRate)} />
        <StatTile label="Real rate" value={formatPercent(steam.realRate)} />
        <StatTile label="In progress" value={steam.inProgress.length} />
        <StatTile label="Completed" value={steam.completed.length} />
        <StatTile label="Favourites" value={favouritesCount} href={favouritesHref} />
      </div>

      <div className="grid grid-cols-1 gap-3 lg:min-h-0 lg:flex-1 lg:grid-cols-2">
        <div className="flex min-h-0 flex-col">
          <SectionHeading className="mb-2">Recently active</SectionHeading>
          {recentGames.length === 0 && (
            <EmptyState placement="inline">No recently played games.</EmptyState>
          )}
          {recentGames.length > 0 && (
            <div className="grid auto-rows-min grid-cols-1 min-h-0 gap-3 overflow-y-auto pr-1 sm:grid-cols-2 lg:flex-1 lg:grid-cols-1">
              {recentGames.map((g) => (
                <RecentGameCard key={g.id} game={g} href={gameHref(g)} />
              ))}
            </div>
          )}
        </div>

        <div className="flex min-h-0 flex-col">
          <div className="mb-2 flex flex-wrap items-end justify-between gap-3">
            <SegmentedTabs
              aria-label="Chart view"
              value={view}
              onChange={setView}
              options={[
                { value: 'distribution', label: 'Distribution' },
                { value: 'progress', label: 'Progress' }
              ]}
            />
            {view === 'progress' && (
              <DateRangeFields
                idPrefix="dash"
                start={start}
                onStartChange={setStart}
                end={end}
                onEndChange={setEnd}
              />
            )}
          </div>

          {view === 'progress' && (
            <>
              {progressLoading && <LoadingState label="progress" />}
              {!progressLoading && progressChartData.length === 0 && (
                <EmptyState placement="inline">No progress data for this range.</EmptyState>
              )}
              {progressChartData.length > 0 && (
                <div className="h-72 w-full lg:h-full lg:min-h-0 lg:flex-1">
                  <SteamProgressChart data={progressChartData} />
                </div>
              )}
            </>
          )}

          {view === 'distribution' && (
            <div className="h-72 w-full lg:h-full lg:min-h-0 lg:flex-1">
              <SteamDistributionChart
                distribution={steam.distribution}
                onBucketClick={onBucketClick}
              />
            </div>
          )}
        </div>
      </div>
    </section>
  )
}
