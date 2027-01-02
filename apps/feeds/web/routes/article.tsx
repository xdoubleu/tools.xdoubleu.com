import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { accepted, answered } from '@platform/lib/api.server'
import { safeArticle } from '@platform/lib/article.server'
import { showDate } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Button } from '@/components/ui/button'
import { DetailHeader } from '@/components/ui/detail-header'
import { EmptyState } from '@/components/ui/states'
import { feeds } from '../app'
import { ArticleBody } from '../components/ArticleBody'
import { BookmarkButton } from '../components/BookmarkButton'
import { ReadToEnd } from '../components/ReadToEnd'
import FeedItemCategories from '../components/FeedItemCategories'
import { feedsApi, loadNames } from '../lib/api.server'
import { changeItem } from '../lib/items.server'
import { streamPage } from '../lib/paging'
import { nameIn } from '../lib/names'

type Asked = { id?: string }

const idOf = ({ id = '' }: Asked) => id

export async function loader(visit: LoaderFunctionArgs) {
  const id = idOf(visit.params)
  const api = feedsApi(visit)
  const params = { path: { id } }
  const query = new URL(visit.request.url).searchParams
  const from = streamPage(query.get('from'))
  if (query.has('opened')) {
    accepted(visit, await api.POST('/items/{id}/openings', { params }))
    // Reloading the page isn't opening the item again.
    return redirect(`/${id}${from === '/' ? '' : `?from=${encodeURIComponent(from)}`}`)
  }
  const [answer, names] = await Promise.all([api.GET('/items/{id}', { params }), loadNames(visit)])
  const { contentHtml, ...item } = answered(visit, answer)
  return {
    item,
    source: nameIn(names, item.feed),
    html: safeArticle(contentHtml, item.link),
    from,
    timeZone: visitorTimeZone(visit.request)
  }
}

export const action = (visit: ActionFunctionArgs) => changeItem(visit, idOf(visit.params))

type ReadButtonProps = { read: boolean }

function ReadButton({ read }: ReadButtonProps) {
  return (
    <Button type="submit" name="intent" value={read ? 'unread' : 'read'}>
      {read ? 'Mark unread' : 'Mark read'}
    </Button>
  )
}

export default function ArticlePage() {
  const { item, source, html, from, timeZone } = useLoaderData<typeof loader>()
  const { title, link, categories, bookmarked } = item
  const read = item.readAt !== undefined
  return (
    <AppFrame app={feeds}>
      <title>{title}</title>
      <DetailHeader
        breadcrumb={[{ label: 'Stream', href: from }, { label: source }]}
        title={title}
        meta={`${source} · ${showDate(item.publishedAt, timeZone)}`}
        status={
          <KeepPlaceForm anchor="" fields={{ from }} className="flex flex-wrap items-center gap-2">
            <ReadButton read={read} />
            <Button type="submit" name="intent" value="dismiss" variant="secondary">
              Dismiss
            </Button>
            <BookmarkButton bookmarked={bookmarked} />
          </KeepPlaceForm>
        }
      />
      <div className="space-y-4">
        <FeedItemCategories categories={categories} />
        {link && (
          <Button asChild variant="link">
            <a href={link} target="_blank" rel="noopener noreferrer">
              View original ↗
            </a>
          </Button>
        )}
        {html ? (
          <>
            {/* Contained, so that nothing in it can be put over the rest of the page. */}
            <ArticleBody html={html} />
            <ReadToEnd read={read} />
          </>
        ) : (
          <EmptyState placement="inline">The text of this item isn’t stored here.</EmptyState>
        )}
        <TimeZoneNote timeZone={timeZone} />
      </div>
    </AppFrame>
  )
}
