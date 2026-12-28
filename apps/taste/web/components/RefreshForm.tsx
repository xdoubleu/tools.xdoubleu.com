import { showDateTime } from '@platform/lib/times'
import { Button } from '@/components/ui/button'

interface RefreshFormProps {
  label: string
  pending: boolean
  /** When it can be asked for again; left out for now. */
  waitUntil?: string
  timeZone: string
}

/** Asks for a new version, unless one is being written or was only just asked for. */
export function RefreshForm({ label, pending, waitUntil, timeZone }: RefreshFormProps) {
  if (pending) return <p className="text-sm text-muted">Refreshing…</p>
  if (waitUntil) {
    return (
      <p className="text-sm text-muted">
        {`Can be refreshed again after ${showDateTime(waitUntil, timeZone)}`}
      </p>
    )
  }
  return (
    <form method="post">
      <Button type="submit" name="intent" value="refresh" variant="secondary">
        {label}
      </Button>
    </form>
  )
}
