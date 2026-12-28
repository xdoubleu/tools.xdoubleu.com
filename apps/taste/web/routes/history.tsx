import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { showDate } from '@platform/lib/times'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { listHref } from '@/lib/listScope'
import { tasteOn } from '../app'
import { DomainLinks } from '../components/DomainLinks'
import { ListTabs } from '../components/ListTabs'
import { isShared, listQuery, tasteApi, type Schemas } from '../lib/api.server'
import { domainLabel, signalBadge } from '../lib/format'
import { hrefWith, readDomain } from '../lib/picks'

const PAGE_SIZE = 50

export async function loader(visit: LoaderFunctionArgs) {
  const { searchParams } = new URL(visit.request.url)
  const shared = isShared(visit)
  const domain = readDomain(searchParams)
  const page = Math.max(1, Math.trunc(Number(searchParams.get('page'))) || 1)
  const part = { limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }
  const query = { ...listQuery(shared), domain, ...part }
  const answer = await tasteApi(visit).GET('/taste/events', { params: { query } })
  return {
    ...answered(visit, answer),
    shared,
    domain,
    page,
    params: searchParams.toString(),
    timeZone: visitorTimeZone(visit.request)
  }
}

type EventRowProps = { event: Schemas['Event']; timeZone: string }

function EventRow({ event, timeZone }: EventRowProps) {
  const { domain, title, creator, at, reason, signal } = event
  const badge = signalBadge(signal)
  const meta = [domainLabel(domain), creator, at && showDate(at, timeZone)]
  return (
    <Card variant="inset" className="flex items-start justify-between gap-3">
      <div className="min-w-0">
        <p className="break-words font-medium">{title}</p>
        <p className="break-words text-xs text-muted">{meta.filter(Boolean).join(' · ')}</p>
        {reason && <p className="text-sm text-subtle">{reason}</p>}
      </div>
      <Badge variant={badge.variant}>{badge.label}</Badge>
    </Card>
  )
}

type PagesProps = { params: string; page: number; more: boolean }

function Pages({ params, page, more }: PagesProps) {
  if (page === 1 && !more) return null
  const hrefOf = (to: number) => hrefWith('/history', params, { page: to > 1 ? String(to) : '' })
  return (
    <nav aria-label="Pages" className="mt-6 flex items-center justify-center gap-4 text-sm">
      {page > 1 && (
        <Button asChild variant="secondary">
          <a href={hrefOf(page - 1)}>Newer</a>
        </Button>
      )}
      <span className="text-muted">{`Page ${page}`}</span>
      {more && (
        <Button asChild variant="secondary">
          <a href={hrefOf(page + 1)}>Older</a>
        </Button>
      )}
    </nav>
  )
}

export default function HistoryPage() {
  const { events, more, shared, domain, page, params, timeZone } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={tasteOn(shared)} current={listHref('/history', shared)}>
      <title>Taste history</title>
      <PageHeader title="History" />
      <ListTabs path="/history" shared={shared} />
      <div className="space-y-4">
        <DomainLinks path="/history" params={params} domain={domain} />
        {events.length === 0 && <EmptyState>Nothing here yet.</EmptyState>}
        <ul className="space-y-2" aria-label="Consumption log">
          {events.map((event) => (
            <li key={`${event.domain}:${event.itemId}`}>
              <EventRow event={event} timeZone={timeZone} />
            </li>
          ))}
        </ul>
        <TimeZoneNote timeZone={timeZone} />
      </div>
      <Pages params={params} page={page} more={more} />
    </AppFrame>
  )
}
