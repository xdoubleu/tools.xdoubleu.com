import { useEffect, useState } from 'react'
import { showDateTime } from '@platform/lib/times'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ProgressBar } from '@/components/ui/progress-bar'
import { pluralize } from '@/lib/format'
import type { Freshness } from '../lib/games.server'
import { REFRESH_POLL_MS, fetchRefreshState, reloadPage } from '../lib/refreshState'

type RefreshFormProps = { freshness: Freshness; timeZone: string }

/** Gets the library from Steam again, and tells how far a running refresh has got. */
export function RefreshForm({ freshness, timeZone }: RefreshFormProps) {
  const [state, setState] = useState(freshness)
  const [hydrated, setHydrated] = useState(false)

  useEffect(() => setHydrated(true), [])

  useEffect(() => {
    setState(freshness)
  }, [freshness])

  useEffect(() => {
    if (!hydrated || !state.running) return
    let busy = false
    let stopped = false
    async function look() {
      if (busy || stopped || document.hidden) return
      busy = true
      try {
        const next = await fetchRefreshState()
        if (stopped) return
        setState((current) => ({ ...current, ...next }))
        if (!next.running) reloadPage()
      } catch {
        // Try again on the next tick.
      } finally {
        busy = false
      }
    }
    const tick = () => void look()
    const timer = setInterval(tick, REFRESH_POLL_MS)
    document.addEventListener('visibilitychange', tick)
    return () => {
      stopped = true
      clearInterval(timer)
      document.removeEventListener('visibilitychange', tick)
    }
  }, [hydrated, state.running])

  const { running, failed, lastSyncedAt, connected } = state
  const processed = state.processed ?? 0
  const total = state.total ?? 0
  if (!connected) {
    return (
      <Alert className="mb-4">
        {'Games come from Steam. '}
        <a href="https://connections.xdoubleu.com" className="font-medium underline">
          Connect Steam in Connections
        </a>
        {' to see yours.'}
      </Alert>
    )
  }
  return (
    <div className="mb-4 space-y-2">
      {/* Without the script, the page comes back by itself until the refresh is done. */}
      {running && !hydrated && <meta httpEquiv="refresh" content="10" />}
      {failed && <Alert tone="danger">The last refresh failed. Try again in a minute.</Alert>}
      <form method="post" className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0 flex-1 space-y-1">
          <p role="status" className="text-sm text-muted">
            {running &&
              (total > 0
                ? `Getting your games from Steam… ${processed} of ${pluralize(total, 'game')}`
                : 'Getting your games from Steam…')}
            {!running && lastSyncedAt && `Last refresh: ${showDateTime(lastSyncedAt, timeZone)}`}
          </p>
          {running && total > 0 && (
            <ProgressBar
              value={processed}
              max={total}
              aria-label="Steam refresh progress"
              valueText={`${processed} of ${pluralize(total, 'game')}`}
            />
          )}
        </div>
        <Button type="submit" name="intent" value="refresh" variant="secondary" disabled={running}>
          {running ? 'Refreshing…' : 'Refresh'}
        </Button>
      </form>
    </div>
  )
}
