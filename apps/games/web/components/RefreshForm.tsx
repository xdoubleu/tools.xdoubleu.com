import { showDateTime } from '@platform/lib/times'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import type { Freshness } from '../lib/games.server'

type RefreshFormProps = { freshness: Freshness; timeZone: string }

/** Gets the library from Steam again, and tells when that was last done. */
export function RefreshForm({ freshness, timeZone }: RefreshFormProps) {
  const { running, failed, lastSyncedAt, connected } = freshness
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
      {/* The page comes back by itself until the refresh is done. */}
      {running && <meta httpEquiv="refresh" content="10" />}
      {failed && <Alert tone="danger">The last refresh failed. Try again in a minute.</Alert>}
      <form method="post" className="flex flex-wrap items-center justify-between gap-2">
        <p role="status" className="text-sm text-muted">
          {running && 'Getting your games from Steam…'}
          {!running && lastSyncedAt && `Last refresh: ${showDateTime(lastSyncedAt, timeZone)}`}
        </p>
        <Button type="submit" name="intent" value="refresh" variant="secondary" disabled={running}>
          {running ? 'Refreshing…' : 'Refresh'}
        </Button>
      </form>
    </div>
  )
}
