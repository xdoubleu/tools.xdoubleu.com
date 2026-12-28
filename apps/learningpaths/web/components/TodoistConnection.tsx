import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ConnectionRow } from '@/components/ui/connection-row'
import type { Schemas } from '../lib/api.server'

interface TodoistConnectionProps {
  todoist: Schemas['Todoist']
  /** When it was connected, on the visitor's clock. */
  connectedAt: string
  /** Where to go to connect, once asked for. */
  url?: string
}

type ConnectProps = { label: string; url?: string }

function Connect({ label, url }: ConnectProps) {
  if (url) {
    return (
      <Button asChild>
        <a href={url}>Continue to Todoist</a>
      </Button>
    )
  }
  return (
    <form method="post">
      <Button type="submit" name="intent" value="connect" variant="secondary">
        {label}
      </Button>
    </form>
  )
}

/** Disconnecting takes two taps: the first tells what it does. */
function Disconnect() {
  return (
    <details>
      <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium text-danger">
        Disconnect…
      </summary>
      <form method="post" className="space-y-2">
        <p className="text-sm text-muted">
          Reminders stop. The project already in Todoist stays there.
        </p>
        <Button type="submit" name="intent" value="disconnect" variant="destructive">
          Disconnect
        </Button>
      </form>
    </details>
  )
}

export function TodoistConnection({ todoist, connectedAt, url }: TodoistConnectionProps) {
  const { connected, needsReconnect } = todoist
  return (
    <div className="space-y-3">
      {needsReconnect && (
        <Alert tone="warn">
          Reconnect Todoist: reminders now need permission to create projects and remove finished
          tasks, so they wait until you do.
        </Alert>
      )}
      <ConnectionRow
        name="Todoist"
        connected={connected}
        detail={connectedAt && `Connected on ${connectedAt}`}
        actions={
          <>
            {(!connected || needsReconnect) && (
              <Connect label={connected ? 'Reconnect' : 'Connect'} url={url} />
            )}
            {connected && <Disconnect />}
          </>
        }
      />
    </div>
  )
}
