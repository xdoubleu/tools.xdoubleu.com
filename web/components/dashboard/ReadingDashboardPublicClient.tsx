import { Link } from '@/components/ui/link'
import {
  useSharedLibrary,
  useSharedBooksProgress,
  useSharedSeries
} from '@/hooks/useDashboardShare'
import DashboardBookCard from '@/components/dashboard/DashboardBookCard'
import ReadingDashboardLayout from '@/components/dashboard/ReadingDashboardLayout'
import { Button } from '@/components/ui/button'
import { useDashboardChartState } from '@/hooks/useDashboardChartState'
import { formatDateTime } from '@/lib/dates'
import { LoadingState, ErrorState } from '@/components/ui/states'

export default function ReadingDashboardPublicClient({ token }: { token: string }) {
  const chart = useDashboardChartState<'ytd' | 'all'>('ytd')

  const { data, error, isLoading } = useSharedLibrary(token)
  const { data: progressData } = useSharedBooksProgress(
    chart.view === 'all' ? token : '',
    chart.start,
    chart.end
  )
  const { data: seriesData } = useSharedSeries(token)
  const library = data?.library
  const allTimeChartData =
    progressData?.progress?.labels?.map((label: string, idx: number) => ({
      label,
      value: parseInt(progressData.progress?.values?.[idx] ?? '0', 10)
    })) ?? []

  if (isLoading && !library) return <LoadingState label="books" />
  if (error && !library) return <ErrorState what="books" />
  if (!library) return null

  return (
    <ReadingDashboardLayout
      library={library}
      chart={chart}
      allTimeChartData={allTimeChartData}
      seriesStates={seriesData?.series}
      renderReadingCard={(ub) => (
        <div className="w-full sm:w-72">
          <DashboardBookCard userBook={ub} />
        </div>
      )}
      // Feeds are hidden from the reading dashboard for now.
      actions={
        <>
          {data?.lastSyncedAt ? (
            <p className="mr-auto text-xs text-muted">
              Last synced: {formatDateTime(data.lastSyncedAt)}
            </p>
          ) : (
            <span className="mr-auto" />
          )}
          <Button asChild variant="secondary">
            <Link href={`/dashboard/reading/${token}/library`}>Browse full library</Link>
          </Button>
        </>
      }
    />
  )
}
