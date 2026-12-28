import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ChoiceLinks } from '@platform/components/ChoiceLinks'
import { LinkTabs } from '@platform/components/LinkTabs'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { PageHeader } from '@/components/ui/page-header'
import { formatPercent, pluralize } from '@/lib/format'
import { games } from '../app'
import { RefreshForm } from '../components/RefreshForm'
import { SearchForm } from '../components/SearchForm'
import { Shelves } from '../components/Shelves'
import { gamesApi } from '../lib/api.server'
import { changeList, loadFreshness } from '../lib/games.server'
import { modeTabs, readView, SHELVES, viewHref, type ShelfId } from '../lib/library'

export async function loader(visit: LoaderFunctionArgs) {
  const view = readView(new URL(visit.request.url).searchParams)
  const api = gamesApi(visit)
  const query = { mode: view.mode }
  const [library, wishlist, series, freshness] = await Promise.all([
    api.GET('/games/library', { params: { query } }),
    api.GET('/games/wishlist'),
    api.GET('/games/series'),
    loadFreshness(visit)
  ])
  return {
    view,
    library: answered(visit, library),
    // The library shows without these too.
    wishlist: wishlist.data ?? null,
    series: series.data ?? null,
    freshness,
    timeZone: visitorTimeZone(visit.request)
  }
}

export const action = changeList

export default function LibraryPage() {
  const { view, library, wishlist, series, freshness, timeZone } = useLoaderData<typeof loader>()
  const { notStarted, inProgress, completed, currentRate, realRate } = library
  const owned = [...inProgress, ...notStarted, ...completed]
  // They ignore the search, so they tell what there is.
  const counts: Record<ShelfId, number> = {
    all: owned.length,
    wishlist: wishlist?.length ?? 0,
    series: series?.length ?? 0,
    'not-started': notStarted.length,
    'in-progress': inProgress.length,
    done: completed.length,
    favourites: owned.filter((game) => game.favourite).length
  }

  return (
    <AppFrame app={games} current="/">
      <title>Games</title>
      <PageHeader
        title="Library"
        description={[
          `Total backlog: ${pluralize(notStarted.length + inProgress.length, 'game')}`,
          `Current rate: ${formatPercent(currentRate)}`,
          `Real rate: ${formatPercent(realRate)}`
        ].join(' · ')}
      />
      <RefreshForm freshness={freshness} timeZone={timeZone} />
      <div className="mb-6 space-y-3">
        <SearchForm view={view} />
        <LinkTabs
          aria-label="Play mode"
          tabs={modeTabs((mode) => viewHref({ ...view, mode }))}
          current={viewHref(view)}
        />
        <ChoiceLinks
          aria-label="Shelves"
          choices={SHELVES.map(({ id, name }) => ({
            href: viewHref({ ...view, shelf: id }),
            label: name,
            active: id === view.shelf,
            count: counts[id]
          }))}
        />
      </div>
      <Shelves view={view} library={library} wishlist={wishlist} series={series} />
      <TimeZoneNote timeZone={timeZone} />
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
