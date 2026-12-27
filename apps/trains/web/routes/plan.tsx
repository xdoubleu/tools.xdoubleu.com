import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered, type Visit } from '@platform/lib/api.server'
import { showDate } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState, ErrorState } from '@/components/ui/states'
import { trains } from '../app'
import { CommuteList, isSaved, SaveCommuteForm } from '../components/CommuteList'
import { JourneyCard } from '../components/JourneyCard'
import { PlanForm } from '../components/PlanForm'
import TrainsAttribution from '../components/TrainsAttribution'
import { trainsApi, type Schemas } from '../lib/api.server'
import {
  chosen,
  nowInput,
  pairLabel,
  planHref,
  readSearch,
  searchTime,
  type End
} from '../lib/plan'

async function findEnd(visit: Visit, text: string): Promise<End> {
  if (!text) return { text, choices: [] }
  const query = { text }
  const { data: choices } = await trainsApi(visit).GET('/trains/stations/meant', {
    params: { query }
  })
  return { text, choices: choices ?? null }
}

type Journeys = {
  /** Null when iRail could not tell. */
  found: Schemas['Journey'][] | null
}

interface JourneyQuery {
  from: string
  to: string
  time: string
  arriveBy: boolean
}

async function findJourneys(visit: Visit, query: JourneyQuery): Promise<Journeys> {
  const { data: found } = await trainsApi(visit).GET('/trains/journeys', { params: { query } })
  return { found: found ?? null }
}

export async function loader(visit: LoaderFunctionArgs) {
  const params = new URL(visit.request.url).searchParams
  const search = readSearch(params)
  if (params.has('swap')) {
    return redirect(planHref({ ...search, from: search.to, to: search.from }))
  }

  const api = trainsApi(visit)
  // Without iRail there are no stations, but still the visitor's commutes.
  const [commutes, stations, from, to] = await Promise.all([
    api.GET('/trains/commutes'),
    api.GET('/trains/stations'),
    findEnd(visit, search.from),
    findEnd(visit, search.to)
  ])
  const timeZone = visitorTimeZone(visit.request)
  const time = searchTime(search.when, timeZone)
  const [origin, destination] = [chosen(from), chosen(to)]
  const page = {
    commutes: answered(visit, commutes),
    stations: stations.data ?? [],
    search,
    from,
    to,
    when: search.when || nowInput(timeZone),
    timeZone,
    whenError: time === null ? 'This is not a date and time.' : undefined
  }
  if (!origin || !destination || time === null) return { ...page, result: null }
  const query = { from: origin.id, to: destination.id, time, arriveBy: search.arrive }
  return { ...page, result: { origin, destination, ...(await findJourneys(visit, query)) } }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const text = (key: string) => {
    const value = form.get(key)
    return typeof value === 'string' ? value.trim() : ''
  }
  const { pathname, search } = new URL(visit.request.url)
  const api = trainsApi(visit)

  if (text('intent') === 'delete') {
    const path = { id: text('id') }
    const { response } = await api.DELETE('/trains/commutes/{id}', { params: { path } })
    // One that is gone already is fine too.
    if (!response.ok && response.status !== 404) answered(visit, { response })
    return redirect(pathname + search)
  }

  const [originId, destinationId] = [text('origin'), text('destination')]
  const label = text('label') || (await defaultLabel(visit, originId, destinationId))
  const saved = await api.POST('/trains/commutes', { body: { label, originId, destinationId } })
  if (saved.response.status === 422) {
    return data({ error: 'Could not save the commute. Try again in a minute.' }, 400)
  }
  // Saved before is fine too.
  if (saved.response.status !== 409) answered(visit, saved)
  return redirect(pathname + search)
}

async function defaultLabel(visit: Visit, from: string, to: string): Promise<string> {
  const [origin, destination] = await Promise.all([findEnd(visit, from), findEnd(visit, to)])
  return pairLabel(chosen(origin) ?? { name: from }, chosen(destination) ?? { name: to })
}

type ResultProps = { journeys: Schemas['Journey'][] | null; timeZone: string }

function Result({ journeys, timeZone }: ResultProps) {
  if (journeys === null) return <ErrorState what="journeys" />
  if (journeys.length === 0) {
    return <EmptyState placement="inline">No trains found for these stations and time.</EmptyState>
  }
  return (
    <>
      <SectionHeading>{showDate(journeys[0].departureAt, timeZone)}</SectionHeading>
      <ul className="space-y-3">
        {journeys.map((journey) => (
          <li key={journey.id}>
            <JourneyCard journey={journey} timeZone={timeZone} />
          </li>
        ))}
      </ul>
    </>
  )
}

export default function PlanPage() {
  const { commutes, result, timeZone, ...form } = useLoaderData<typeof loader>()
  const failed = useActionData<typeof action>()

  return (
    <AppFrame app={trains} current="/trains">
      <title>Trains</title>
      <PageHeader title="Plan a journey" />
      <div className="space-y-8">
        {failed && <Alert tone="danger">{failed.error}</Alert>}
        {commutes.length > 0 && <CommuteList commutes={commutes} />}
        <PlanForm {...form} />
        {result && (
          <section className="space-y-3">
            <Result journeys={result.found} timeZone={timeZone} />
            {!isSaved(commutes, result.origin, result.destination) && (
              <SaveCommuteForm from={result.origin} to={result.destination} />
            )}
          </section>
        )}
        <div>
          <TimeZoneNote timeZone={timeZone} />
          <TrainsAttribution />
        </div>
      </div>
    </AppFrame>
  )
}
