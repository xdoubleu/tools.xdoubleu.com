import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { accepted, answered } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { feeds as app } from '../app'
import { FailingFeeds } from '../components/FailingFeeds'
import { FeedCard } from '../components/FeedCard'
import { feedsApi, loadFeeds } from '../lib/api.server'

const SAYS = {
  added: 'Subscribed. Its items are on their way to the stream.',
  refreshing: 'Looking for new items. They show up in the stream.'
}

export async function loader(visit: LoaderFunctionArgs) {
  const api = feedsApi(visit)
  const [feeds, stats, drops, failing] = await Promise.all([
    loadFeeds(visit),
    api.GET('/feeds/stats'),
    api.GET('/feeds/suggestions/drops'),
    api.GET('/feeds/unhealthy')
  ])
  const { searchParams } = new URL(visit.request.url)
  const said = (['added', 'refreshing'] as const).find((name) => searchParams.has(name))
  return {
    feeds,
    stats: answered(visit, stats),
    drops: answered(visit, drops),
    // Refused to everyone who isn't an admin.
    failing: failing.response.status === 403 ? null : answered(visit, failing),
    notice: said && SAYS[said],
    timeZone: visitorTimeZone(visit.request)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const api = feedsApi(visit)
  const params = { path: { id: text(form, 'id') } }
  switch (text(form, 'intent')) {
    case 'save': {
      const body = { title: text(form, 'title'), expiryDays: Number(text(form, 'expiryDays')) }
      accepted(visit, await api.PUT('/feeds/subscriptions/{id}', { params, body }))
      break
    }
    case 'refresh':
      accepted(visit, await api.POST('/feeds/subscriptions/{id}/refresh', { params }))
      return redirect('/manage?refreshing')
    case 'delete':
      accepted(visit, await api.DELETE('/feeds/subscriptions/{id}', { params }))
      break
    case 'keep':
      accepted(visit, await api.DELETE('/feeds/suggestions/drops/{id}', { params }))
      break
    default:
      throw new Response(null, { status: 400 })
  }
  return redirect(`/manage${anchor(form)}`)
}

export default function ManagePage() {
  const { feeds, stats, drops, failing, notice, timeZone } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={app} current="/manage">
      <title>Manage feeds</title>
      <PageHeader title="Feeds you follow" />
      {notice && (
        <Alert tone="success" className="mb-4">
          {notice}
        </Alert>
      )}
      {feeds.length === 0 && (
        <EmptyState
          action={
            <Button asChild>
              <a href="/add">Add a feed</a>
            </Button>
          }
        >
          No feed subscriptions yet.
        </EmptyState>
      )}
      <div className="space-y-8">
        <ul aria-label="Feeds" className="space-y-3">
          {feeds.map((feed) => (
            <FeedCard
              key={feed.id}
              feed={feed}
              stats={stats.find((one) => one.feed === feed.id)}
              drop={drops.find((one) => one.feed === feed.id)}
              timeZone={timeZone}
            />
          ))}
        </ul>
        {failing && <FailingFeeds feeds={failing} />}
        <TimeZoneNote timeZone={timeZone} />
      </div>
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
