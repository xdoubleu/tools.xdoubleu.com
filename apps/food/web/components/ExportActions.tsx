import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'

const PATH = '/shoppinglist/export'

interface ExportActionsProps {
  text: string
  note: string
  without: string[]
}

/** Download, copy or share the shopping list; copy and share need JavaScript. */
export function ExportActions({ text, note, without }: ExportActionsProps) {
  const [shown, setShown] = useState(false)
  const [said, setSaid] = useState('')
  useEffect(() => setShown(true), [])
  const params = new URLSearchParams(without.map((one) => ['without', one]))

  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value)
      setSaid('Copied.')
    } catch {
      setSaid('Could not copy. Download the list instead.')
    }
  }

  function share() {
    if (navigator.share) {
      // Closing the share sheet is not a problem to tell about.
      void navigator.share({ text: note }).catch(() => {})
      return
    }
    void copy(note)
  }

  return (
    <div className="flex flex-wrap gap-2">
      <Button asChild>
        <a href={`${PATH}.txt${params.size ? `?${params}` : ''}`}>Download</a>
      </Button>
      <Button
        type="button"
        variant="secondary"
        data-copy={text}
        hidden={!shown}
        onClick={() => void copy(text)}
      >
        Copy
      </Button>
      <Button type="button" variant="secondary" data-share={note} hidden={!shown} onClick={share}>
        Share
      </Button>
      <p id="export-said" role="status" className="self-center text-sm text-muted">
        {said}
      </p>
    </div>
  )
}
