import { Card } from '@/components/ui/card'
import { LinkCard } from '@/components/ui/link-card'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import type { Journey } from '@/lib/gen/trains/v1/trains_pb'
import { formatTime } from '@/lib/dates'

function formatDuration(departureIso: string, arrivalIso: string): string {
  const minutes = Math.round(
    (new Date(arrivalIso).getTime() - new Date(departureIso).getTime()) / 60000
  )
  const hours = Math.floor(minutes / 60)
  const remainder = minutes % 60
  return hours > 0 ? `${hours}h ${remainder}m` : `${remainder}m`
}

function transfersLabel(transfers: number): string {
  if (transfers === 0) return 'Direct'
  return transfers === 1 ? '1 change' : `${transfers} changes`
}

type JourneyRowProps = { journey: Journey }

export function JourneyRow({ journey }: JourneyRowProps) {
  const trains = journey.legs.map((leg) => leg.tripShortName).join(', ')

  if (!journey.journeyId) {
    // The api always sets journey_id; without one there's no detail page.
    return (
      <Card>
        <JourneyRowContent journey={journey} trains={trains} />
      </Card>
    )
  }

  return (
    <LinkCard href={`/trains/${encodeURIComponent(journey.journeyId)}`}>
      <JourneyRowContent journey={journey} trains={trains} />
    </LinkCard>
  )
}

type JourneyRowContentProps = { journey: Journey; trains: string }

function JourneyRowContent({ journey, trains }: JourneyRowContentProps) {
  return (
    <>
      <div className="flex items-center justify-between gap-3">
        <div className="text-fg">
          <span className="font-semibold">{formatTime(journey.departureTime)}</span>
          <span className="mx-1.5 text-muted">→</span>
          <span className="font-semibold">{formatTime(journey.arrivalTime)}</span>
        </div>
        <span className="shrink-0 text-sm text-muted">
          {formatDuration(journey.departureTime, journey.arrivalTime)}
        </span>
      </div>
      <p className="mt-1 text-sm text-muted">
        {transfersLabel(journey.transfers)} · {trains}
      </p>
    </>
  )
}

interface JourneyResultsProps {
  ready: boolean
  isLoading: boolean
  error: unknown
  journeys: Journey[]
}

/** Route overview list plus its empty/degraded states. */
export default function JourneyResults({ ready, isLoading, error, journeys }: JourneyResultsProps) {
  if (!ready) return null
  if (isLoading) return <LoadingState placement="page" label="journeys" />
  if (error) return <ErrorState placement="page" what="journeys" />
  if (journeys.length === 0) {
    return <EmptyState placement="page">No trains found for this station pair and time.</EmptyState>
  }

  return (
    <div className="space-y-3">
      {journeys.map((journey) => (
        <JourneyRow key={`${journey.departureTime}-${journey.arrivalTime}`} journey={journey} />
      ))}
    </div>
  )
}
