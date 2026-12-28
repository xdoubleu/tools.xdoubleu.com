import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { pluralize } from '@/lib/format'

type SuggestionsNoteProps = { rules: number; drops: number }

/** Leads to what would tidy the stream; gone once each suggestion is taken or dismissed. */
export function SuggestionsNote({ rules, drops }: SuggestionsNoteProps) {
  if (rules + drops === 0) return null
  const what = [
    rules > 0 && pluralize(rules, 'suggested filter'),
    drops > 0 && `${pluralize(drops, 'feed')} worth dropping`
  ]
  return (
    <Alert className="mb-4">
      <p>{`${what.filter(Boolean).join(' and ')} to tidy your stream.`}</p>
      <div className="flex flex-wrap gap-x-4">
        {rules > 0 && (
          <Button asChild variant="link">
            <a href="/settings#suggestions">Review filters</a>
          </Button>
        )}
        {drops > 0 && (
          <Button asChild variant="link">
            <a href="/manage">Review feeds</a>
          </Button>
        )}
      </div>
    </Alert>
  )
}
