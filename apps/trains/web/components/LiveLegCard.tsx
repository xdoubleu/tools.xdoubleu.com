import { showTime } from '@platform/lib/times'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import type { Schemas } from '../lib/api.server'
import StopStatusBadge from './StopStatusBadge'

type StopRowProps = { stop: Schemas['Stop']; timeZone: string }

function StopRow({ stop, timeZone }: StopRowProps) {
  const at = stop.arrivalAt ?? stop.departureAt
  const facts = [at && showTime(at, timeZone), stop.platform && `Platform ${stop.platform}`].filter(
    Boolean
  )
  return (
    <li className="flex items-center justify-between gap-3 py-2">
      <div className="min-w-0">
        <p className="break-words font-medium">{stop.station}</p>
        <p className="text-sm text-muted">{facts.join(' · ')}</p>
      </div>
      <div className="shrink-0">
        <StopStatusBadge status={stop.status} delaySeconds={stop.delaySeconds} />
      </div>
    </li>
  )
}

type LiveLegCardProps = { leg: Schemas['LiveLeg']; timeZone: string }

/** One train of the journey: its stops with their live state, and its notices. */
export function LiveLegCard({ leg, timeZone }: LiveLegCardProps) {
  return (
    <Card className="space-y-3">
      <div className="flex items-center justify-between gap-3">
        <SectionHeading>
          {leg.headsign ? `${leg.train} → ${leg.headsign}` : leg.train}
        </SectionHeading>
        {leg.cancelled && <Badge variant="danger">Cancelled</Badge>}
      </div>
      {leg.alerts.map((alert, i) => (
        <Alert key={i} tone="warn">
          <p className="font-medium">{alert.title}</p>
          {alert.description && <p>{alert.description}</p>}
        </Alert>
      ))}
      {leg.stops.length === 0 ? (
        <EmptyState placement="inline">No live data for this train.</EmptyState>
      ) : (
        <ul className="divide-y divide-border">
          {leg.stops.map((stop, i) => (
            <StopRow key={i} stop={stop} timeZone={timeZone} />
          ))}
        </ul>
      )}
    </Card>
  )
}
