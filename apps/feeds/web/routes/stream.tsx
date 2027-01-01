import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { UndoNotice } from '@platform/components/UndoNotice'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { feeds } from '../app'
import { LoadMoreLink } from '../components/LoadMoreLink'
import { OfflinePrefetcher } from '../components/OfflinePrefetcher'
import { RestoreStreamPlace } from '../components/RestoreStreamPlace'
import { StreamItem } from '../components/StreamItem'
import { SuggestionsNote } from '../components/SuggestionsNote'
import { feedsApi, type Schemas } from '../lib/api.server'
import { changeItem } from '../lib/items.server'
import { firstOf, moreAt, pageAt, shownOn } from '../lib/paging'

// Where the parts of the stream's page went that now are pages of their own.
const SHEETS: Partial<Record<string, string>> = {
  manage: '/manage',
  settings: '/settings',
  saved: '/saved',
  hidden: '/hidden'
}

/** What the visitor just did to an item, and the intent that undoes it. */
function noticeOf({ searchParams }: URL) {
  const dismissed = searchParams.get('dismissed')
  if (dismissed) return { id: dismissed, message: 'Dismissed', undo: 'undismiss' }
  const read = searchParams.get('read')
  return read ? { id: read, message: 'Marked as read', undo: 'unread' } : undefined
}

export async function loader(visit: LoaderFunctionArgs) {
  const url = new URL(visit.request.url)
  const sheet = SHEETS[url.searchParams.get('sheet') ?? '']
  if (sheet) {
    const feed = url.searchParams.get('feed')
    return redirect(feed ? `${sheet}?${new URLSearchParams({ feed })}` : sheet)
  }
  const api = feedsApi(visit)
  const [page, ruleAnswer, dropAnswer] = await Promise.all([
    firstOf<Schemas['StreamItem']>(shownOn(url), async (query) =>
      answered(visit, await api.GET('/stream', { params: { query } }))
    ),
    api.GET('/suggestions/rules'),
    api.GET('/suggestions/drops')
  ])
  const { items, more } = page
  const rules = answered(visit, ruleAnswer)
  const drops = answered(visit, dropAnswer)
  const signature = [
    ...rules.map((rule) => `r:${rule.feed}:${rule.category}`),
    ...drops.map((drop) => `d:${drop.feed}`)
  ]
    .sort()
    .join('|')
  return {
    items,
    more: moreAt(url, more),
    rules: rules.length,
    drops: drops.length,
    signature,
    notice: noticeOf(url),
    page: pageAt(url),
    timeZone: visitorTimeZone(visit.request),
    now: Temporal.Now.instant().epochMilliseconds
  }
}

export const action = (visit: ActionFunctionArgs) => changeItem(visit)

export default function StreamPage() {
  const { items, more, rules, drops, signature, notice, page, timeZone, now } =
    useLoaderData<typeof loader>()
  return (
    <AppFrame app={feeds} current="/">
      <title>Feeds</title>
      <PageHeader title="Stream" />
      <SuggestionsNote rules={rules} drops={drops} signature={signature} />
      <div id="stream-region">
        {items.length === 0 && <EmptyState>Nothing to read right now.</EmptyState>}
        <ul aria-label="Items" className="space-y-3">
          {items.map((item, i) => (
            <StreamItem
              key={item.id}
              item={item}
              next={items[i + 1]?.id}
              timeZone={timeZone}
              now={now}
              from={page}
            />
          ))}
        </ul>
        <LoadMoreLink href={more} last={items.at(-1)?.id} />
        <div className="mt-6">
          <TimeZoneNote timeZone={timeZone} />
        </div>
        {notice && (
          <UndoNotice
            message={notice.message}
            page={page}
            undo={notice.undo}
            fields={{ id: notice.id, anchor: `item-${notice.id}` }}
          />
        )}
      </div>
      <OfflinePrefetcher ids={items.map((item) => item.id)} />
      <RestoreStreamPlace />
    </AppFrame>
  )
}
