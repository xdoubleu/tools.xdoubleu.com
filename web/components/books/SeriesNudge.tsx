import { useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Link } from '@/components/ui/link'
import { useSeriesList } from '@/hooks/useSeriesList'
import type { Book, LibraryResponse } from '@/lib/gen/books/v1/library_pb'
import { nextVolumeLabel, seriesHref, seriesNudge } from '@/lib/books/series'

const dismissedKey = (name: string) => `seriesNudgeDismissed:${name}`

/** Points at the series the reader is midway through; dismissing hides it for that series on this device. Never blocks anything. */
export default function SeriesNudge({
  library,
  book
}: {
  library: LibraryResponse | undefined
  book: Pick<Book, 'title' | 'seriesName' | 'seriesPosition'>
}) {
  const { data: listed } = useSeriesList()
  const [dismissedNames, setDismissedNames] = useState<string[]>([])
  const series = seriesNudge(library, listed, book)

  if (!series?.next) return null
  if (dismissedNames.includes(series.name)) return null
  if (localStorage.getItem(dismissedKey(series.name)) === '1') return null

  const dismiss = () => {
    localStorage.setItem(dismissedKey(series.name), '1')
    setDismissedNames((names) => [...names, series.name])
  }

  return (
    <Alert tone="info" className="flex flex-wrap items-center gap-2">
      <p className="min-w-0 flex-1">
        You&apos;re midway through{' '}
        <Button asChild variant="link">
          <Link href={seriesHref(series.name)}>{series.name}</Link>
        </Button>
        ; next up: {nextVolumeLabel(series.next)}
      </p>
      <Button variant="ghost" size="sm" onClick={dismiss}>
        Dismiss
      </Button>
    </Alert>
  )
}
