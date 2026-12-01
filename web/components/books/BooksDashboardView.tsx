import { Fragment, type ReactNode } from 'react'
import type { LibraryResponse, SeriesSummary, UserBook } from '@/lib/gen/books/v1/library_pb'
import { StatTile } from '@/components/ui/stat'
import BooksProgressChart from '@/components/books/BooksProgressChart'
import BooksSeriesProgress from '@/components/books/BooksSeriesProgress'
import { DateRangeFields } from '@/components/ui/date-range-fields'
import { SectionHeading } from '@/components/ui/section-heading'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { ytdProgress } from '@/lib/books/ytdProgress'
import { statusLabel } from '@/lib/books/bookShelves'
import { inProgressSeries } from '@/lib/books/series'
import type { DashboardChartState } from '@/hooks/useDashboardChartState'
import { EmptyState } from '@/components/ui/states'

/**
 * Books stats view: headline numbers, progress charts and the reading
 * section. Mutating actions are passed in so the page owns them.
 */
export default function BooksDashboardView({
  library,
  chart,
  allTimeChartData,
  renderReadingCard,
  actions,
  seriesStates
}: {
  library: LibraryResponse
  chart: DashboardChartState<'ytd' | 'all'>
  allTimeChartData: { label: string; value: number }[]
  renderReadingCard: (ub: UserBook) => ReactNode
  actions: ReactNode
  /** The owner's listed series; only the in-progress ones show. */
  seriesStates?: SeriesSummary[]
}) {
  const { view, setView, start, setStart, end, setEnd } = chart
  const reading = library.reading
  const ytd = ytdProgress(library.finished)
  const series = inProgressSeries(library, seriesStates)

  return (
    <section className="flex flex-col gap-3 lg:h-full lg:min-h-0">
      <div className="flex flex-wrap items-center justify-end gap-2">{actions}</div>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        <StatTile
          label="Total books"
          value={reading.length + library.wishlist.length + library.finished.length}
        />
        <StatTile label={statusLabel('currently-reading')} value={reading.length} />
        <StatTile label={statusLabel('read')} value={library.finished.length} />
        <StatTile label="Read this year" value={ytd.total} />
        <StatTile label={statusLabel('to-read')} value={library.wishlist.length} />
      </div>

      <div className="grid grid-cols-1 gap-3 lg:min-h-0 lg:flex-1 lg:grid-cols-2">
        <div className="flex min-h-0 flex-col gap-3">
          <div className="flex min-h-0 flex-col lg:flex-1">
            <SectionHeading className="mb-2">Currently reading</SectionHeading>
            {reading.length === 0 && (
              <EmptyState placement="inline">No books in progress.</EmptyState>
            )}
            {reading.length > 0 && (
              <div className="grid min-h-0 grid-cols-1 content-start gap-3 overflow-y-auto pr-1 sm:grid-cols-[repeat(auto-fill,minmax(18rem,1fr))] lg:flex-1">
                {reading.map((ub) => (
                  <Fragment key={ub.id}>{renderReadingCard(ub)}</Fragment>
                ))}
              </div>
            )}
          </div>

          {series.length > 0 && (
            <div className="flex min-h-0 flex-col lg:max-h-[40%]">
              <SectionHeading className="mb-2">Series</SectionHeading>
              <div className="min-h-0 overflow-y-auto pr-1">
                <BooksSeriesProgress series={series} />
              </div>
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
                { value: 'ytd', label: 'This year' },
                { value: 'all', label: 'All time' }
              ]}
            />

            {view === 'all' && (
              <DateRangeFields
                idPrefix="books-dash"
                start={start}
                onStartChange={setStart}
                end={end}
                onEndChange={setEnd}
              />
            )}
          </div>

          {view === 'ytd' && (
            <>
              {ytd.series.length === 0 && (
                <EmptyState placement="inline">No books finished this year yet.</EmptyState>
              )}
              {ytd.series.length > 0 && <BooksProgressChart data={ytd.series} />}
            </>
          )}

          {view === 'all' && <BooksProgressChart data={allTimeChartData} />}
        </div>
      </div>
    </section>
  )
}
