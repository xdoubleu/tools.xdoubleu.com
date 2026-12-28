import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { GroupedList } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { listHref } from '@/lib/listScope'
import { moviesOn } from '../app'
import { ListTabs } from '../components/ListTabs'
import { SearchResult } from '../components/SearchResult'
import TmdbAttribution from '../components/TmdbAttribution'
import { isShared, listQuery, moviesApi, type Schemas } from '../lib/api.server'
import { LIST_FIELD } from '../lib/backlog'

type Results = { found?: Schemas['Found'][]; problem?: string }

async function find(visit: Visit, shared: boolean, query: string): Promise<Results> {
  if (query.length < 2) {
    // Asks for something small, to send someone without access away.
    const list = { query: { ...listQuery(shared), limit: 1 } }
    answered(visit, await moviesApi(visit).GET('/movies/titles', { params: list }))
    return query ? { problem: 'Search for at least two characters.' } : {}
  }
  const params = { query: { ...listQuery(shared), query: query.slice(0, 200) } }
  const answer = await moviesApi(visit).GET('/movies/search', { params })
  if (answer.response.status === 503) {
    return { problem: 'TMDB is not configured yet, so search is unavailable.' }
  }
  if (answer.response.status >= 500) return { problem: 'Search failed. Try again.' }
  return { found: answered(visit, answer) }
}

export async function loader(visit: LoaderFunctionArgs) {
  const shared = isShared(visit)
  const query = new URL(visit.request.url).searchParams.get('q')?.trim() ?? ''
  return {
    shared,
    query,
    ...(await find(visit, shared, query)),
    today: todayIn(visitorTimeZone(visit.request))
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const add = text(form, 'add')
  const body = {
    type: text(form, 'type') === 'series' ? 'series' : 'movie',
    tmdbId: Number(text(form, 'tmdbId')),
    status: add === 'want' ? 'want' : 'watched',
    unknownDate: add === 'long-ago'
  } as const
  const params = { query: listQuery(isShared(visit)) }
  accepted(visit, await moviesApi(visit).POST('/movies/titles', { params, body }))
  const { pathname, search } = new URL(visit.request.url)
  return redirect(pathname + search + anchor(form))
}

export default function AddPage() {
  const { shared, query, found, problem, today } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={moviesOn(shared)} current={listHref('/add', shared)}>
      <title>Add a title</title>
      <PageHeader title="Add a title" />
      <ListTabs path="/add" shared={shared} />
      <form action="/add" role="search" className="mb-6 flex gap-2">
        {shared && <Input type="hidden" {...LIST_FIELD} readOnly />}
        <Input
          type="search"
          name="q"
          aria-label="Search TMDB"
          placeholder="Movie or series name…"
          autoComplete="off"
          defaultValue={query}
          autoFocus={!query}
          required
        />
        <Button type="submit">Search</Button>
      </form>
      {problem && <Alert tone="danger">{problem}</Alert>}
      {query && found?.length === 0 && (
        <EmptyState>{`No movies or series match “${query}”.`}</EmptyState>
      )}
      {found && found.length > 0 && (
        <GroupedList aria-label="Search results">
          {found.map((one) => (
            <SearchResult key={`${one.type}-${one.tmdbId}`} found={one} today={today} />
          ))}
        </GroupedList>
      )}
      <TmdbAttribution />
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
