import { showTime } from '@platform/lib/times'
import { LinkCard } from '@/components/ui/link-card'
import type { Schemas } from '../lib/api.server'
import { changes, duration, journeyHref } from '../lib/journeys'

type JourneyCardProps = { journey: Schemas['Journey']; timeZone: string }

/** One way to get there, leading to its live state. */
export function JourneyCard({ journey, timeZone }: JourneyCardProps) {
  const { departureAt, arrivalAt } = journey
  return (
    <LinkCard href={journeyHref(journey.id)}>
      <span className="flex items-center justify-between gap-3">
        <span className="font-semibold">
          {`${showTime(departureAt, timeZone)} → ${showTime(arrivalAt, timeZone)}`}
        </span>
        <span className="shrink-0 text-sm text-muted">{duration(departureAt, arrivalAt)}</span>
      </span>
      <span className="mt-1 block text-sm text-muted">
        {`${changes(journey.transfers)} · ${journey.legs.map((leg) => leg.train).join(', ')}`}
      </span>
    </LinkCard>
  )
}
