import { nextVolumeLabel, type SeriesProgress } from '@/lib/books/series'
import { Card } from '@/components/ui/card'
import { ProgressBar } from '@/components/ui/progress-bar'

/** In-progress series with their next volume. Plain text, as the public dashboard shares it. */
export default function BooksSeriesProgress({ series }: { series: SeriesProgress[] }) {
  return (
    <ul className="flex flex-col gap-3">
      {series.map((s) => (
        <li key={s.name}>
          <Card>
            <div className="flex items-baseline justify-between gap-2 text-sm">
              <span className="truncate">{s.name}</span>
              <span className="shrink-0 text-xs text-muted">
                {s.read} of {s.total} read
              </span>
            </div>
            <ProgressBar
              className="mt-1"
              value={s.total > 0 ? Math.round((s.read / s.total) * 100) : 0}
              aria-label={`${s.name} progress`}
            />
            {s.next && (
              <p className="mt-1 text-xs text-muted">
                Next: {nextVolumeLabel(s.next)}
                {!s.next.owned && ' · not in library'}
              </p>
            )}
          </Card>
        </li>
      ))}
    </ul>
  )
}
