import { useState } from 'react'
import { useDropSuggestions } from '@/hooks/useFeedDropSuggestions'
import { useFilterRuleSuggestions } from '@/hooks/useFeedRuleSuggestions'
import { feedSheetHref } from '@/components/feeds/FeedsHeader'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Link } from '@/components/ui/link'

const DISMISSED_KEY = 'feeds:nudgeDismissed'

// Dismissing hides the nudge until the suggestions change.
function readDismissed(): string | null {
  return typeof window === 'undefined' ? null : window.localStorage.getItem(DISMISSED_KEY)
}

// A dismissible card above the stream when there are filter-rule or drop suggestions; it opens the
// sheet that acts on them.
export default function FeedSuggestionsNudge() {
  const { data: rules } = useFilterRuleSuggestions()
  const { data: drops } = useDropSuggestions()
  const [dismissed, setDismissed] = useState(readDismissed)

  const ruleKeys = (rules?.suggestions ?? []).map((s) => `r:${s.feedId}:${s.category}`)
  const dropKeys = (drops?.suggestions ?? []).map((s) => `d:${s.feedId}`)
  const signature = [...ruleKeys, ...dropKeys].sort().join('|')
  if (!signature || signature === dismissed) return null

  const dismiss = () => {
    window.localStorage.setItem(DISMISSED_KEY, signature)
    setDismissed(signature)
  }

  return (
    <Card padding="sm" className="mx-auto mb-3 flex max-w-xl flex-col gap-2">
      <p className="text-sm">
        {ruleKeys.length > 0 &&
          `${ruleKeys.length} suggested filter${ruleKeys.length > 1 ? 's' : ''}`}
        {ruleKeys.length > 0 && dropKeys.length > 0 && ' and '}
        {dropKeys.length > 0 &&
          `${dropKeys.length} feed${dropKeys.length > 1 ? 's' : ''} worth dropping`}{' '}
        to tidy your stream.
      </p>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={dismiss}>
          Dismiss
        </Button>
        {dropKeys.length > 0 && (
          <Button asChild variant="secondary" size="sm">
            <Link href={feedSheetHref('manage')}>Review feeds</Link>
          </Button>
        )}
        {ruleKeys.length > 0 && (
          <Button asChild size="sm">
            <Link href={feedSheetHref('settings')}>Review filters</Link>
          </Button>
        )}
      </div>
    </Card>
  )
}
