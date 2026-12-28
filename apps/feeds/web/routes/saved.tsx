import { useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { showDate } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { feeds } from '../app'
import { BookmarkButton } from '../components/BookmarkButton'
import { ItemCard } from '../components/ItemCard'
import { LoadMoreLink } from '../components/LoadMoreLink'
import { SavedTabs } from '../components/SavedTabs'
import { loadNames } from '../lib/api.server'
import { changeItem, loadItems } from '../lib/items.server'
import { nameIn } from '../lib/names'
import { moreAt } from '../lib/paging'

export async function loader(visit: LoaderFunctionArgs) {
  const [{ items, more }, names] = await Promise.all([
    loadItems(visit, { view: 'saved' }),
    loadNames(visit)
  ])
  return {
    items,
    names,
    more: moreAt(new URL(visit.request.url), more),
    timeZone: visitorTimeZone(visit.request)
  }
}

export const action = (visit: ActionFunctionArgs) => changeItem(visit)

export default function SavedPage() {
  const { items, names, more, timeZone } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={feeds} current="/saved">
      <title>Saved items</title>
      <PageHeader title="Saved" />
      <SavedTabs current="/saved" />
      {items.length === 0 && <EmptyState>No saved items.</EmptyState>}
      <ul aria-label="Bookmarked items" className="space-y-3">
        {items.map(({ id, title, feed, publishedAt }) => (
          <ItemCard
            key={id}
            id={id}
            title={title}
            href={`/${id}`}
            source={`${nameIn(names, feed)} · ${showDate(publishedAt, timeZone)}`}
            actions={
              <KeepPlaceForm anchor="" fields={{ id }} className="flex justify-end">
                <BookmarkButton bookmarked />
              </KeepPlaceForm>
            }
          />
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
