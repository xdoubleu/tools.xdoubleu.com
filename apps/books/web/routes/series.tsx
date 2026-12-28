import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { Problem } from '../components/Problem'
import { Volumes } from '../components/Volumes'
import { afterForm, booksApi, loadLibrary, loadSeriesList, type Schemas } from '../lib/api.server'
import { changeSeries } from '../lib/changes.server'
import { ownShelves } from '../lib/library'
import { seriesDescription } from '../lib/volumes'

type State = Schemas['SeriesSummary']['state']

export async function loader(visit: LoaderFunctionArgs) {
  const { name = '' } = visit.params
  const params = { path: { name } }
  const [answer, listed, library] = await Promise.all([
    booksApi(visit).GET('/books/series/{name}', { params }),
    loadSeriesList(visit),
    loadLibrary(visit)
  ])
  const series = answered(visit, answer)
  const followed = listed.find((one) => one.name === name)?.state
  const state: State | undefined = series.notASeries ? 'not-a-series' : followed
  return { series, state, shelves: ownShelves(library) }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const problem = await changeSeries(visit, visit.params.name ?? '', text(form, 'intent'))
  return afterForm(visit, form, problem)
}

const STATES: Record<State, string> = {
  'in-progress': 'In progress',
  wanted: 'Wanted',
  finished: 'Finished',
  dropped: 'Dropped',
  'not-a-series': 'Not treated as a series'
}

type Step = { intent: string; label: string }

const FOLLOW: Step = { intent: 'follow', label: 'Add series' }
const DROP: Step = { intent: 'drop', label: 'Drop series' }
const NO_SERIES: Step = { intent: 'not-a-series', label: 'Not a reading series' }

/** What can be done with a series now. */
function stepsFrom(state?: State): Step[] {
  switch (state) {
    case undefined:
      return [FOLLOW, NO_SERIES]
    case 'dropped':
      return [{ intent: 'undrop', label: 'Undo' }, NO_SERIES]
    case 'not-a-series':
      return [{ intent: 'a-series', label: 'Undo' }]
    default:
      return [DROP, NO_SERIES]
  }
}

export default function SeriesPage() {
  const { series, state, shelves } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const { name, volumes, incomplete } = series
  return (
    <AppFrame app={books} current="/library">
      <title>{name}</title>
      <PageHeader
        breadcrumb={[{ label: 'Series', href: '/library?shelf=series' }, { label: name }]}
        title={name}
        description={seriesDescription(series)}
      />
      <Problem attempt={attempt} />
      <KeepPlaceForm anchor="" className="mb-6 flex flex-wrap items-center gap-2">
        {state && <Badge variant="secondary">{STATES[state]}</Badge>}
        {stepsFrom(state).map(({ intent, label }) => (
          <Button key={intent} type="submit" name="intent" value={intent} variant="secondary">
            {label}
          </Button>
        ))}
      </KeepPlaceForm>
      {incomplete && (
        <Alert tone="info" className="mb-4">
          Hardcover couldn’t be asked, so missing volumes aren’t shown.
        </Alert>
      )}
      {volumes.length === 0 ? (
        <EmptyState>No books in this series yet.</EmptyState>
      ) : (
        <Volumes volumes={volumes} shelves={shelves} />
      )}
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
