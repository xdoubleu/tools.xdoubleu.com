import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { showDateTime } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Card } from '@/components/ui/card'
import { PageHeader, PageHeaderLink } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { Unfold } from '../components/Unfold'
import { booksApi, refuse, type Schemas } from '../lib/api.server'

/** What one of the visitor's Kobos asked, and what it got back. */
export async function loader(visit: LoaderFunctionArgs) {
  const api = booksApi(visit)
  const params = { path: { id: visit.params.id ?? '' } }
  const [devices, log] = await Promise.all([
    api.GET('/books/kobo/devices'),
    api.GET('/books/kobo/devices/{id}/log', { params })
  ])
  const entries = answered(visit, log)
  const device = answered(visit, devices).find(({ id }) => id === visit.params.id)
  return {
    device: device ?? refuse(404),
    entries: entries.toReversed(),
    timeZone: visitorTimeZone(visit.request)
  }
}

type HeadersProps = { label: string; headers?: Record<string, string> }

const Headers = ({ label, headers }: HeadersProps) =>
  headers ? (
    <div>
      <p className="text-muted">{label}:</p>
      <ul className="break-all font-mono">
        {Object.entries(headers).map(([name, value]) => (
          <li key={name}>
            {name}: {value}
          </li>
        ))}
      </ul>
    </div>
  ) : null

type BodyProps = { title: string; body?: string }

const Body = ({ title, body }: BodyProps) =>
  body ? (
    <Unfold title={title}>
      <pre className="whitespace-pre-wrap break-all font-mono">{body}</pre>
    </Unfold>
  ) : null

type EntryProps = { entry: Schemas['KoboLogEntry']; timeZone: string }

const Entry = ({ entry, timeZone }: EntryProps) => (
  <li>
    <Card padding="sm" className="space-y-1 text-xs">
      <p className="break-all font-mono">
        <span className="font-semibold">{entry.method}</span> {entry.path}{' '}
        <span className="text-muted">→ {entry.status}</span>
      </p>
      <p className="text-muted">{showDateTime(entry.time, timeZone)}</p>
      {entry.query && <p className="break-all font-mono text-muted">?{entry.query}</p>}
      {entry.notes && <p className="break-all">{entry.notes}</p>}
      <Headers label="Request headers" headers={entry.requestHeaders} />
      <Headers label="Response headers" headers={entry.responseHeaders} />
      <Headers label="Kobo store headers" headers={entry.upstreamHeaders} />
      <div className="flex flex-wrap gap-x-4">
        <Body title="Request body" body={entry.requestBody} />
        <Body title="Response body" body={entry.responseBody} />
      </div>
    </Card>
  </li>
)

export default function KoboLogPage() {
  const { device, entries, timeZone } = useLoaderData<typeof loader>()
  const title = `Log of ${device.name}`
  return (
    <AppFrame app={books} current="/settings">
      <title>{title}</title>
      <PageHeader
        breadcrumb={[{ label: 'Settings', href: '/settings' }, { label: title }]}
        title={title}
        description="Kept in memory only, so a restart of the server empties it."
        actions={<PageHeaderLink href={`/settings/kobos/${device.id}/log`}>Refresh</PageHeaderLink>}
      />
      {entries.length === 0 && (
        <EmptyState placement="inline">
          {device.logging
            ? 'Nothing logged yet. Sync your Kobo, then refresh.'
            : 'Debug logging is off. Turn it on in Settings, then sync your Kobo.'}
        </EmptyState>
      )}
      <ul className="space-y-2">
        {entries.map((entry, index) => (
          <Entry key={index} entry={entry} timeZone={timeZone} />
        ))}
      </ul>
      {entries.length > 0 && <TimeZoneNote timeZone={timeZone} />}
    </AppFrame>
  )
}
