import { useState } from 'react'
import { useSteam, useSteamProgress, type SteamMode } from '@/hooks/useGames'
import { SectionHeading } from '@/components/ui/section-heading'
import { StatTile } from '@/components/ui/stat'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import SteamDistributionChart from '@/components/games/SteamDistributionChart'
import SteamProgressChart from '@/components/games/SteamProgressChart'
import { Button } from '@/components/ui/button'
import { DateRangeFields } from '@/components/ui/date-range-fields'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { cn } from '@/lib/cn'
import { oneYearAgo, today } from '@/lib/dates'
import { formatPercent } from '@/lib/format'

// ponytail: panel width mirrors dialog.tsx's rightContentClass (`w-[calc(100%-3rem)] max-w-md`)
// so the close handle sits flush on the panel's left edge; keep the two in sync.
const PANEL_OFFSET = 'right-[min(calc(100%_-_3rem),28rem)]'

function GamesStatsPanelContent() {
  const [progressStart, setProgressStart] = useState(oneYearAgo())
  const [progressEnd, setProgressEnd] = useState(today())
  const [mode, setMode] = useState<SteamMode>('all')

  const { data: steamData, error: steamError, isLoading: steamLoading } = useSteam(mode)
  const { data: progressData, isLoading: progressLoading } = useSteamProgress(
    progressStart,
    progressEnd
  )

  const steam = steamData?.steam
  const progressSteam = progressData?.steam
  const progressChartData =
    progressSteam?.labels?.map((label, idx) => ({
      label,
      value: parseFloat(progressSteam.values?.[idx] ?? '0')
    })) ?? []

  return (
    <div className="flex flex-col gap-6">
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

      {steamLoading && <LoadingState placement="inline" label="stats" />}
      {steamError && <ErrorState placement="inline" what="Steam data" />}

      {steam && (
        <>
          <div className="grid grid-cols-2 gap-3">
            <StatTile label="Total backlog" value={steam.totalBacklog} />
            <StatTile label="Current rate" value={formatPercent(steam.currentRate)} />
            <StatTile label="Real rate" value={formatPercent(steam.realRate)} />
            <StatTile label="In progress" value={steam.inProgress.length} />
            <StatTile label="Completed" value={steam.completed.length} />
          </div>

          <div>
            <SectionHeading level="eyebrow" className="mb-2">
              Distribution
            </SectionHeading>
            <div className="h-64 w-full">
              <SteamDistributionChart distribution={steam.distribution} />
            </div>
          </div>

          <div>
            <div className="mb-2 flex flex-wrap items-end justify-between gap-3">
              <SectionHeading level="eyebrow">Progress</SectionHeading>
              <DateRangeFields
                idPrefix="panel"
                start={progressStart}
                onStartChange={setProgressStart}
                end={progressEnd}
                onEndChange={setProgressEnd}
              />
            </div>
            {progressLoading && <LoadingState placement="inline" label="progress" />}
            {!progressLoading && progressChartData.length === 0 && (
              <EmptyState placement="inline">No progress data for this range.</EmptyState>
            )}
            {progressChartData.length > 0 && (
              <div className="h-64 w-full">
                <SteamProgressChart data={progressChartData} />
              </div>
            )}
          </div>
        </>
      )}
    </div>
  )
}

export default function GamesStatsPanel() {
  const [open, setOpen] = useState(false)

  return (
    <>
      {!open && (
        <Button
          variant="secondary"
          size="sm"
          aria-label="Open library stats"
          onClick={() => setOpen(true)}
        >
          Library stats
        </Button>
      )}
      <Dialog open={open} onOpenChange={setOpen} modal={false}>
        <DialogContent side="right" className="overflow-x-hidden">
          <DialogHeader>
            <DialogTitle>Library stats</DialogTitle>
          </DialogHeader>
          {open && <GamesStatsPanelContent />}
        </DialogContent>
      </Dialog>
      {open && (
        <Button
          variant="secondary"
          size="sm"
          className={cn(
            'fixed top-1/2 z-60 min-w-11 -translate-y-1/2 rounded-l-xl rounded-r-none',
            PANEL_OFFSET
          )}
          aria-label="Close library stats"
          onClick={() => setOpen(false)}
        >
          ›
        </Button>
      )}
    </>
  )
}
