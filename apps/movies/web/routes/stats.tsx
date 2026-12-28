import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { BarList } from '@platform/components/BarList'
import { answered } from '@platform/lib/api.server'
import { PageHeader } from '@/components/ui/page-header'
import { RatingStars } from '@/components/ui/rating-stars'
import { SectionHeading } from '@/components/ui/section-heading'
import { RankedList, StatTile, StatTileGrid } from '@/components/ui/stat'
import { EmptyState } from '@/components/ui/states'
import { monthLabel } from '@/lib/dates'
import { listHref } from '@/lib/listScope'
import { moviesOn } from '../app'
import { ListTabs } from '../components/ListTabs'
import { isShared, listQuery, moviesApi, type Schemas } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const shared = isShared(visit)
  const params = { query: listQuery(shared) }
  const stats = await moviesApi(visit).GET('/movies/stats', { params })
  return { shared, stats: answered(visit, stats) }
}

type FiguresProps = { stats: Schemas['Stats'] }

function Figures({ stats }: FiguresProps) {
  const { months, genres, ratings, moviesWatched, seriesWatched, seasonsWatched } = stats
  const rated = ratings.some((titles) => titles > 0)
  if (moviesWatched + seriesWatched + seasonsWatched === 0 && !rated) {
    return (
      <EmptyState>Nothing watched yet. Mark a movie or season watched to see stats.</EmptyState>
    )
  }
  return (
    <div className="space-y-8">
      <StatTileGrid columns={3}>
        <StatTile label="Movies watched" value={moviesWatched} />
        <StatTile label="Series watched" value={seriesWatched} />
        <StatTile label="Seasons watched" value={seasonsWatched} />
      </StatTileGrid>
      <section className="space-y-3">
        <SectionHeading>Watched per month</SectionHeading>
        <BarList
          aria-label="Watched per month"
          kinds={['Movies', 'Seasons']}
          bars={months.map(({ month, movies, seasons }) => ({
            label: monthLabel(month),
            values: [movies, seasons]
          }))}
        />
        <p className="text-xs text-muted">
          Watches without a date aren’t counted here. Months are those in Brussels.
        </p>
      </section>
      <div className="grid grid-cols-1 gap-6 sm:grid-cols-2">
        <RankedList
          title="Top genres"
          empty="No genres yet."
          items={genres.map(({ name, titles }) => ({ key: name, label: name, value: titles }))}
        />
        <RankedList
          title="Ratings"
          empty="No ratings yet."
          items={(rated ? [5, 4, 3, 2, 1] : []).map((stars) => ({
            key: String(stars),
            label: <RatingStars value={stars} />,
            value: ratings[stars - 1]
          }))}
        />
      </div>
    </div>
  )
}

export default function StatsPage() {
  const { shared, stats } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={moviesOn(shared)} current={listHref('/stats', shared)}>
      <title>Movie stats</title>
      <PageHeader title="Stats" />
      <ListTabs path="/stats" shared={shared} />
      <Figures stats={stats} />
    </AppFrame>
  )
}
