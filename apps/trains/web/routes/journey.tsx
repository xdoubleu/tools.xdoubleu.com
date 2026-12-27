import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { showDate, showTime } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { trains } from '../app'
import { Disruption } from '../components/Disruption'
import { LiveLegCard } from '../components/LiveLegCard'
import TrainsAttribution from '../components/TrainsAttribution'
import { trainsApi } from '../lib/api.server'
import { isLive, journeyHref } from '../lib/journeys'

export async function loader(visit: LoaderFunctionArgs) {
  const path = { id: visit.params.journeyId ?? '' }
  const answer = await trainsApi(visit).GET('/trains/journeys/{id}', { params: { path } })
  // An address that holds no journey is one that doesn't exist.
  if (answer.response.status === 422) throw new Response(null, { status: 404 })
  const journey = answered(visit, answer)
  return {
    id: path.id,
    journey,
    live: isLive(journey),
    updatedAt: new Date().toISOString(),
    timeZone: visitorTimeZone(visit.request)
  }
}

export default function JourneyPage() {
  const { id, journey, live, updatedAt, timeZone } = useLoaderData<typeof loader>()
  const stops = journey.legs.flatMap((leg) => leg.stops)
  const title =
    stops.length > 0 ? `${stops[0].station} → ${stops[stops.length - 1].station}` : 'Journey'
  const times = [journey.departureAt, journey.arrivalAt].map((at) => showTime(at, timeZone))

  return (
    <AppFrame app={trains}>
      <title>{title}</title>
      <PageHeader
        title={title}
        description={`${showDate(journey.departureAt, timeZone)}, ${times.join(' → ')}`}
        actions={
          <Button asChild variant="secondary">
            <a href={journeyHref(id)}>Refresh</a>
          </Button>
        }
      />
      <div className="space-y-4">
        <p id="journey-updated" className="text-sm text-muted">
          {`Updated at ${showTime(updatedAt, timeZone)}.`}
        </p>
        {/* web/public/trains-journey.js replaces this for as long as it is marked live. */}
        <div id="journey" data-live={live || undefined} className="space-y-3">
          {journey.alternative && (
            <Disruption alternative={journey.alternative} timeZone={timeZone} />
          )}
          {journey.legs.map((leg, i) => (
            <LiveLegCard key={i} leg={leg} timeZone={timeZone} />
          ))}
        </div>
        <div>
          <TimeZoneNote timeZone={timeZone} />
          <TrainsAttribution />
        </div>
      </div>
      {live && <script src="/trains-journey.js" defer />}
    </AppFrame>
  )
}
