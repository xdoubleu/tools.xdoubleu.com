import { Link } from '@/components/ui/link'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { JourneyRow } from '@/components/trains/JourneyResults'
import type { JourneyAlternative } from '@/lib/gen/trains/v1/trains_pb'
import { EmptyState } from '@/components/ui/states'

type JourneyAlternativePanelProps = {
  alternative: JourneyAlternative
}

/**
 * Inline re-plan shown when realtime data shows the planned journey broke:
 * the reason, the new itinerary, and a confirm action. Decided server-side.
 */
export default function JourneyAlternativePanel({ alternative }: JourneyAlternativePanelProps) {
  const journey = alternative.journey

  return (
    <Alert tone="warn" className="p-4">
      <div className="flex items-center gap-2">
        <Badge variant="warn">Journey disrupted</Badge>
      </div>
      <p className="mt-2 text-sm text-fg">{alternative.reason}</p>

      {journey ? (
        <>
          <p className="mt-3 text-xs font-medium text-muted">
            Alternative from {alternative.fromStopName}
          </p>
          <div className="mt-1">
            <JourneyRow journey={journey} />
          </div>
          {journey.journeyId && (
            <Button asChild variant="default" className="mt-3 w-full sm:w-auto">
              <Link href={`/trains/${encodeURIComponent(journey.journeyId)}`}>
                Switch to this journey
              </Link>
            </Button>
          )}
        </>
      ) : (
        <EmptyState placement="inline" className="mt-3">
          No alternative route found from {alternative.fromStopName} right now.
        </EmptyState>
      )}
    </Alert>
  )
}
