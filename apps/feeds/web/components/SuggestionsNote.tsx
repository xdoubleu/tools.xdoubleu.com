import { useEffect, useState } from 'react'
import { X } from 'lucide-react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { pluralize } from '@/lib/format'

const KEY = 'feeds:suggestions-hidden'

interface SuggestionsNoteProps {
  rules: number
  drops: number
  /** Changes when the suggestions do, so hiding lasts until then. */
  signature: string
}

/** Leads to what would tidy the stream; gone once each suggestion is taken or dismissed. */
export function SuggestionsNote({ rules, drops, signature }: SuggestionsNoteProps) {
  const [hidden, setHidden] = useState(false)

  useEffect(() => {
    try {
      if (localStorage.getItem(KEY) === signature) setHidden(true)
    } catch {
      // Storage unavailable; the note stays visible.
    }
  }, [signature])

  if (rules + drops === 0 || hidden) return null
  const what = [
    rules > 0 && pluralize(rules, 'suggested filter'),
    drops > 0 && `${pluralize(drops, 'feed')} worth dropping`
  ]
  function hide() {
    try {
      localStorage.setItem(KEY, signature)
    } catch {
      // Storage unavailable; it hides for this page only.
    }
    setHidden(true)
  }
  return (
    <Alert className="mb-4">
      <div className="flex items-start justify-between gap-2">
        <div className="space-y-1">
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
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="Hide suggestions"
          onClick={hide}
        >
          <X aria-hidden className="size-4" />
        </Button>
      </div>
    </Alert>
  )
}
