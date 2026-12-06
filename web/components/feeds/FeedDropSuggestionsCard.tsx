import { useId, useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { useDeleteFeed } from '@/hooks/useFeeds'
import { useDismissDropSuggestion, useDropSuggestions } from '@/hooks/useFeedDropSuggestions'
import { feedLabel } from '@/lib/feeds/feedLabel'
import type { DropSuggestion } from '@/lib/gen/feeds/v1/feeds_pb'

function reasonText(s: DropSuggestion): string {
  if (s.reason === 'failing') {
    const error = s.lastError ? `: ${s.lastError}` : ''
    return `failed to update ${s.consecutiveFailures} times in a row${error}`
  }
  return `you dismissed ${s.dismissedCount} of its ${s.itemCount} recent items`
}

function SuggestionRow({
  suggestion,
  onError
}: {
  suggestion: DropSuggestion
  onError: (message: string | null) => void
}) {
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

// Suggests dropping feeds that keep failing or that the user almost always
// dismisses; hidden while there are none. Nothing is removed without a click.
export default function FeedDropSuggestionsCard({ className }: { className?: string }) {
  const { data } = useDropSuggestions()
  const [error, setError] = useState<string | null>(null)
  const suggestions = data?.suggestions ?? []

  if (suggestions.length === 0 && !error) return null

  return (
    <Card padding="none" className={className}>
      <CardHeader>
        <CardTitle>Drop this feed?</CardTitle>
        <CardDescription>
          Feeds that keep failing, or whose recent items you almost always dismiss. Nothing is
          removed unless you confirm.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        {error && <Alert tone="danger">{error}</Alert>}
        {suggestions.length > 0 && (
          <ul className="space-y-2">
            {suggestions.map((s) => (
              <SuggestionRow key={s.feedId} suggestion={s} onError={setError} />
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  )
}
