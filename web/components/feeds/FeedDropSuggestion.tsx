import { useId, useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { useDeleteFeed } from '@/hooks/useFeeds'
import { useDismissDropSuggestion } from '@/hooks/useFeedDropSuggestions'
import { feedLabel } from '@/lib/feeds/feedLabel'
import type { DropSuggestion } from '@/lib/gen/feeds/v1/feeds_pb'

function reasonText(s: DropSuggestion): string {
  if (s.reason === 'failing') {
    const error = s.lastError ? `: ${s.lastError}` : ''
    return `failed to update ${s.consecutiveFailures} times in a row${error}`
  }
  return `you dismissed ${s.dismissedCount} of its ${s.itemCount} recent items`
}

type SuggestionRowProps = {
  suggestion: DropSuggestion
  onError: (message: string | null) => void
}

function SuggestionRow({ suggestion, onError }: SuggestionRowProps) {
  const deleteFeed = useDeleteFeed()
  const dismiss = useDismissDropSuggestion()
  const [pending, setPending] = useState<'drop' | 'dismiss' | null>(null)
  const textId = useId()

  const run = (kind: 'drop' | 'dismiss', failure: string) => async () => {
    setPending(kind)
    onError(null)
    try {
      await (kind === 'drop' ? deleteFeed(suggestion.feedId) : dismiss(suggestion.feedId))
    } catch {
      onError(failure)
    } finally {
      setPending(null)
    }
  }

  return (
    <li>
      <Card variant="inset" className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <p id={textId} className="min-w-0 flex-1 break-words text-sm">
          {feedLabel({ title: suggestion.feedTitle, url: suggestion.feedUrl })} ·{' '}
          {reasonText(suggestion)}
        </p>
        <div className="flex gap-2">
          <Button
            size="sm"
            variant="destructive"
            disabled={pending !== null}
            aria-describedby={textId}
            onClick={() => void run('drop', 'Removing the feed failed. Please try again.')()}
          >
            {pending === 'drop' ? 'Removing…' : 'Remove feed'}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={pending !== null}
            aria-describedby={textId}
            onClick={() =>
              void run('dismiss', 'Dismissing the suggestion failed. Please try again.')()
            }
          >
            {pending === 'dismiss' ? 'Dismissing…' : 'Keep'}
          </Button>
        </div>
      </Card>
    </li>
  )
}

type FeedDropSuggestionProps = { suggestion: DropSuggestion }

// Offers to drop a feed that keeps failing or that the user almost always dismisses. Nothing is
// removed without a click.
export default function FeedDropSuggestion({ suggestion }: FeedDropSuggestionProps) {
  const [error, setError] = useState<string | null>(null)

  return (
    <div className="mt-2 space-y-2">
      {error && <Alert tone="danger">{error}</Alert>}
      <ul>
        <SuggestionRow suggestion={suggestion} onError={setError} />
      </ul>
    </div>
  )
}
