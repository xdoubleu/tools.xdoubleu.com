import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import type { Schemas } from '../lib/api.server'
import { JourneyCard } from './JourneyCard'

type DisruptionProps = { alternative: Schemas['Alternative']; timeZone: string }

/** Why the planned journey no longer works, and what to take instead. */
export function Disruption({ alternative, timeZone }: DisruptionProps) {
  const { reason, fromStation, journey } = alternative
  return (
    <Alert tone="warn" className="space-y-3 py-4">
      <Badge variant="warn">Journey disrupted</Badge>
      <p>{reason}</p>
      {journey ? (
        <>
          <p className="font-medium">{`Take this one from ${fromStation}:`}</p>
          <JourneyCard journey={journey} timeZone={timeZone} />
        </>
      ) : (
        <p>{`No other way found from ${fromStation} right now.`}</p>
      )}
    </Alert>
  )
}
