import { Clapperboard } from 'lucide-react'
import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { listHref } from '@/lib/listScope'
import { moviesOn } from '../app'
import { BacklogFilters } from '../components/BacklogFilters'
import { ListTabs } from '../components/ListTabs'
import { TitleCard } from '../components/TitleCard'
import TmdbAttribution from '../components/TmdbAttribution'
import { isShared, listQuery, moviesApi } from '../lib/api.server'
import { filterQuery, narrows, pageHref, readFilter } from '../lib/backlog'

export async function loader(visit: LoaderFunctionArgs) {
  const { searchParams } = new URL(visit.request.url)
  const filter = readFilter(searchParams)
  const shared = isShared(visit)
  const query = { ...listQuery(shared), ...filterQuery(filter) }
  const answer = await moviesApi(visit).GET('/movies/titles', { params: { query } })
  return {
    ...answered(visit, answer),
    filter,
    shared,
    params: searchParams.toString(),
    today: todayIn(visitorTimeZone(visit.request))
  }
}

type PagesProps = { params: string; page: number; more: boolean }

function Pages({ params, page, more }: PagesProps) {
  if (page === 1 && !more) return null
  return (
    <nav aria-label="Pages" className="mt-6 flex items-center justify-center gap-4 text-sm">
      {page > 1 && (
        <Button asChild variant="secondary">
          <a href={pageHref(params, page - 1)}>Previous</a>
        </Button>
      )}
      <span className="text-muted">{`Page ${page}`}</span>
      {more && (
        <Button asChild variant="secondary">
          <a href={pageHref(params, page + 1)}>Next</a>
        </Button>
      )}
    </nav>
  )
}

export default function BacklogPage() {
  const { titles, more, filter, shared, params, today } = useLoaderData<typeof loader>()
  const add = listHref('/add', shared)
  const nothingYet = titles.length === 0 && !narrows(filter) && filter.page === 1

  return (
    <AppFrame app={moviesOn(shared)} current={listHref('/', shared)}>
      <title>Movies</title>
      <PageHeader title="Movies & series" />
      <ListTabs path="/" shared={shared} />
      {!nothingYet && <BacklogFilters filter={filter} shared={shared} />}
      {nothingYet && (
        <EmptyState
          icon={Clapperboard}
          action={
            <Button asChild>
              <a href={add}>Add a title</a>
            </Button>
          }
        >
          Nothing here yet. Add your first title.
        </EmptyState>
      )}
      {!nothingYet && titles.length === 0 && <EmptyState>No titles match.</EmptyState>}
      <CollectionGrid columns={2}>
        {titles.map((title) => (
          <TitleCard key={title.id} title={title} today={today} shared={shared} />
        ))}
      </CollectionGrid>
      <Pages params={params} page={filter.page} more={more} />
      <TmdbAttribution />
    </AppFrame>
  )
}
