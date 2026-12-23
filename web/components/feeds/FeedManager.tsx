import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/dialog'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { focusById } from '@/lib/focusById'
import AddFeedForm from '@/components/feeds/AddFeedForm'
import FeedDropSuggestion from '@/components/feeds/FeedDropSuggestion'
import FeedExpirySelect from '@/components/feeds/FeedExpirySelect'
import { useDropSuggestions } from '@/hooks/useFeedDropSuggestions'
import { useFeeds, useDeleteFeed, useRefreshFeed, useFeedStats } from '@/hooks/useFeeds'
import type { DropSuggestion, Feed, FeedStats } from '@/lib/gen/feeds/v1/feeds_pb'
import { formatDateTime } from '@/lib/dates'
import { formatNumber } from '@/lib/format'

// 0 means fewer than 2 items, so no cadence yet.
function formatInterval(hours: number): string {
  if (hours <= 0) return 'cadence unknown'
  if (hours < 24) return `every ~${Math.round(hours)}h`
  return `every ~${formatNumber(hours / 24)}d`
}

type FeedRowProps = {
  feed: Feed
  suggestion?: DropSuggestion
  stats?: FeedStats
}

function FeedRow({ feed, suggestion, stats }: FeedRowProps) {
  const deleteFeed = useDeleteFeed()
  const refreshFeed = useRefreshFeed()
  const [busy, setBusy] = useState(false)
  const [status, setStatus] = useState('')
  const [confirming, setConfirming] = useState(false)

  const run = async (action: () => Promise<string | void>) => {
    setBusy(true)
    setStatus('')
    try {
      const message = await action()
      if (message) setStatus(message)
    } catch {
      setStatus('Action failed.')
    } finally {
      setBusy(false)
    }
  }

  const isEmailFeed = feed.sourceType === 'email'
  const name = feed.title || feed.url || 'Email newsletter'

  return (
    <li>
      <Card padding="sm">
        <div className="flex flex-wrap items-center gap-2">
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-medium">{name}</p>
            {!isEmailFeed && <p className="truncate text-xs text-muted">{feed.url}</p>}
          </div>
          {!isEmailFeed && (
            <Button
              size="sm"
              variant="secondary"
              disabled={busy}
              onClick={() =>
                void run(async () => {
                  const resp = await refreshFeed(feed.id)
                  return `Ingested ${resp.ingested} item(s).`
                })
              }
            >
              Refresh
            </Button>
          )}
          <Button
            size="sm"
            variant="destructive"
            disabled={busy}
            onClick={() => setConfirming(true)}
          >
            Remove
          </Button>
        </div>
        <div className="mt-2">
          <FeedExpirySelect feed={feed} />
        </div>
        {stats && (
          <p className="mt-1 text-xs text-muted">
            {stats.itemCount} items · {Math.round(stats.readRate * 100)}% read ·{' '}
            {formatInterval(stats.avgIntervalHours)}
          </p>
        )}
        <div className="mt-1 space-y-0.5">
          {feed.lastError && (
            // eslint-disable-next-line ui/use-primitives -- the last poll's stored error, not a live failure
            <p className="break-words text-xs text-danger">
              {isEmailFeed ? 'Last email failed' : 'Last poll failed'}: {feed.lastError}
            </p>
          )}
          {feed.lastFetchedAt && !feed.lastError && (
            <p className="text-xs text-muted">
              {isEmailFeed ? 'Verified — last email received' : 'Last fetched'}{' '}
              {formatDateTime(feed.lastFetchedAt)}
            </p>
          )}
          {isEmailFeed && !feed.lastFetchedAt && !feed.lastError && (
            <p className="text-xs text-muted">
              Waiting for your first email — give the address above to the newsletter, then check
              back here.
            </p>
          )}
          {status && <p className="text-xs text-muted">{status}</p>}
        </div>
        {suggestion && <FeedDropSuggestion suggestion={suggestion} />}
      </Card>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={`Remove ${name}?`}
        description="Its items, bookmarks and filter rules are deleted too."
        confirmLabel="Remove"
        pendingLabel="Removing…"
        destructive
        pending={busy}
        onConfirm={() => void run(() => deleteFeed(feed.id)).then(() => setConfirming(false))}
      />
    </li>
  )
}

export default function FeedManager() {
  const { data, error, isLoading } = useFeeds()

  const { data: dropData } = useDropSuggestions()
  const { data: statsData } = useFeedStats()

  const feeds = data?.feeds ?? []
  const statsByFeed = new Map((statsData?.stats ?? []).map((s) => [s.feedId, s]))
  const suggestionByFeed = new Map((dropData?.suggestions ?? []).map((s) => [s.feedId, s]))

  return (
    <div>
      <AddFeedForm />

      {isLoading && <LoadingState placement="inline" className="mt-3" />}
      {error && <ErrorState placement="inline" what="feeds" className="mt-3" />}
      {!isLoading && !error && feeds.length === 0 && (
        <EmptyState
          placement="inline"
          className="mt-3"
          action={
            <Button size="sm" onClick={() => focusById('feed-url')}>
              Add a feed
            </Button>
          }
        >
          No feed subscriptions yet.
        </EmptyState>
      )}
      {feeds.length > 0 && (
        <ul className="mt-3 space-y-2">
          {feeds.map((feed) => (
            <FeedRow
              key={feed.id}
              feed={feed}
              suggestion={suggestionByFeed.get(feed.id)}
              stats={statsByFeed.get(feed.id)}
            />
          ))}
        </ul>
      )}
    </div>
  )
}
