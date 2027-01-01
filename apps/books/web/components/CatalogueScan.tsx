import { useEffect } from 'react'
import { useRevalidator } from 'react-router'
import { showDateTime } from '@platform/lib/times'
import { ProgressBar } from '@/components/ui/progress-bar'
import type { Schemas } from '../lib/api.server'

type CatalogueScanProps = { scan: Schemas['ScanState']; timeZone: string }

const EVERY = 1000

/** The catalogue lookup, updating itself while the scan runs. */
export function CatalogueScan({ scan, timeZone }: CatalogueScanProps) {
  const revalidator = useRevalidator()
  const { running, lastRun, processed, total } = scan

  useEffect(() => {
    if (!running) return
    const timer = setInterval(() => {
      if (revalidator.state === 'idle') void revalidator.revalidate()
    }, EVERY)
    return () => clearInterval(timer)
  }, [running, revalidator])

  const counted = processed !== undefined && total !== undefined
  return (
    <div className="space-y-2">
      {running && (
        <div className="space-y-2">
          <p className="text-sm text-muted" role="status">
            {counted
              ? `Looking books up… ${processed} of ${total} books.`
              : 'Busy now. Reload the page to see whether it is done.'}
          </p>
          {counted && (
            <ProgressBar
              value={processed}
              max={Math.max(1, total)}
              aria-label="Look-up progress"
              valueText={`${processed} of ${total} books`}
            />
          )}
        </div>
      )}
      {!running && (
        <p className="text-sm text-muted">
          {lastRun ? `Last done ${showDateTime(lastRun, timeZone)}.` : 'Never done.'}
        </p>
      )}
    </div>
  )
}
