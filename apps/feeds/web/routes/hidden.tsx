import { useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { feeds } from '../app'
import { FeedSelect } from '../components/FeedSelect'
import { HiddenItem } from '../components/HiddenItem'
import { LoadMoreLink } from '../components/LoadMoreLink'
import { SavedTabs } from '../components/SavedTabs'
import { loadNames, type Schemas } from '../lib/api.server'
import { changeItem, loadItems } from '../lib/items.server'
import { moreAt } from '../lib/paging'

const hiddenAt = ({ filteredAt, expiredAt }: Schemas['Item']) =>
  Date.parse(filteredAt ?? expiredAt ?? '')

export async function loader(visit: LoaderFunctionArgs) {
  const url = new URL(visit.request.url)
  const feed = url.searchParams.get('feed') ?? ''
  const [expired, filtered, names] = await Promise.all([
    loadItems(visit, { view: 'expired', feed }),
    loadItems(visit, { view: 'filtered', feed }),
    loadNames(visit)
  ])
  return {
    items: [...expired.items, ...filtered.items].sort((a, b) => hiddenAt(b) - hiddenAt(a)),
    more: moreAt(url, expired.more || filtered.more),
    names,
    feed,
    restored: url.searchParams.has('restored'),
    timeZone: visitorTimeZone(visit.request)
  }
}

export const action = (visit: ActionFunctionArgs) => changeItem(visit)

export default function HiddenPage() {
  const { items, more, names, feed, restored, timeZone } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={feeds} current="/saved">
      <title>Hidden items</title>
      <PageHeader
        title="Saved"
        description="Hidden items expired unread, or matched one of your filter rules."
      />
      <SavedTabs current="/hidden" />
      {restored && (
        <Alert tone="success" className="mb-4">
          Restored to the stream.
        </Alert>
      )}
      <form action="/hidden" className="mb-4 flex gap-2">
        <FeedSelect names={names} defaultValue={feed} aria-label="Filter by feed" />
        <Button type="submit" variant="secondary">
          Show
        </Button>
      </form>
      {items.length === 0 && <EmptyState>No hidden items.</EmptyState>}
      <ul aria-label="Hidden items" className="space-y-3">
        {items.map((item) => (
          <HiddenItem key={item.id} item={item} names={names} timeZone={timeZone} />
        ))}
      </ul>
      <LoadMoreLink href={more} last={items.at(-1)?.id} />
      <div className="mt-6">
        <TimeZoneNote timeZone={timeZone} />
      </div>
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
