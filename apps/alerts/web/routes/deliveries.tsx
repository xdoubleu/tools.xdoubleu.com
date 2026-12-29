import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { showDateTime } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Card, CardTitle } from '@/components/ui/card'
import { Link } from '@/components/ui/link'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { alerts } from '../app'
import { alertsApi, type Schemas } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const deliveries = answered(
    visit,
    await alertsApi(visit).GET('/alerts/deliveries', { params: { query: { limit: 100 } } })
  )
  return { deliveries, timeZone: visitorTimeZone(visit.request) }
}

type DeliveryStatus = Schemas['Delivery']['status']

type StatusVariant = 'success' | 'danger' | 'secondary'

interface StatusInfo {
  label: string
  variant: StatusVariant
}

const STATUS: Record<DeliveryStatus, StatusInfo> = {
  sent: { label: 'Sent', variant: 'success' },
  failed: { label: 'Failed', variant: 'danger' },
  ignored: { label: 'Ignored', variant: 'secondary' }
}

const safeUrl = (url: string) => /^https?:\/\//i.test(url)

interface DeliveryCardProps {
  delivery: Schemas['Delivery']
  timeZone: string
}

function DeliveryCard({ delivery, timeZone }: DeliveryCardProps) {
  const status = STATUS[delivery.status]
  const labels = Object.entries(delivery.labels)
  return (
    <li>
      <Card className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <CardTitle className="min-w-0 flex-1 break-words">
            {delivery.summary || delivery.rule || 'Alert'}
          </CardTitle>
          <Badge variant={status.variant}>{status.label}</Badge>
        </div>
        <p className="break-words text-sm text-muted">
          {[
            showDateTime(delivery.receivedAt, timeZone),
            delivery.source,
            delivery.rule && `Rule: ${delivery.rule}`,
            delivery.severity && `Severity: ${delivery.severity}`,
            delivery.destination && `Destination: ${delivery.destination}`
          ]
            .filter(Boolean)
            .join(' · ')}
        </p>
        {delivery.result && <p className="break-words text-sm">{`Result: ${delivery.result}`}</p>}
        {delivery.error && <Alert tone="danger">{`Error: ${delivery.error}`}</Alert>}
        {delivery.sourceUrl && safeUrl(delivery.sourceUrl) && (
          <p className="break-words text-sm">
            <Link href={delivery.sourceUrl} className="underline">
              Open in source
            </Link>
          </p>
        )}
        {labels.length > 0 && (
          <p className="break-words text-sm text-muted">
            {`Labels: ${labels.map(([key, value]) => `${key}=${value}`).join(', ')}`}
          </p>
        )}
      </Card>
    </li>
  )
}

export default function DeliveriesPage() {
  const { deliveries, timeZone } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={alerts} current="/deliveries">
      <title>Deliveries</title>
      <PageHeader
        title="Deliveries"
        description="The latest alerts and what happened to them, newest first."
      />
      {deliveries.length === 0 ? (
        <EmptyState>No deliveries yet.</EmptyState>
      ) : (
        <div className="space-y-3">
          <TimeZoneNote timeZone={timeZone} />
          <ul aria-label="Deliveries" className="space-y-3">
            {deliveries.map((delivery) => (
              <DeliveryCard key={delivery.id} delivery={delivery} timeZone={timeZone} />
            ))}
          </ul>
        </div>
      )}
    </AppFrame>
  )
}
