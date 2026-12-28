import { Button } from '@/components/ui/button'
import type { Schemas } from '../lib/api.server'

interface ReminderNoteProps {
  paused: boolean
  todoist: Schemas['Todoist']
}

function words({ paused, todoist }: ReminderNoteProps): string {
  if (paused) return 'This path is paused, so it has no Todoist reminders.'
  if (!todoist.available) return 'Todoist can’t be reached from here yet.'
  if (todoist.needsReconnect) return 'Reminders wait until you reconnect Todoist.'
  if (!todoist.connected) return 'Get this path’s next step in Todoist.'
  return 'This path’s next step appears in your “Learning paths” project in Todoist, once no other path has a step of the same type open.'
}

/** Where this path's reminders stand. */
export function ReminderNote(props: ReminderNoteProps) {
  const { paused, todoist } = props
  const toSettings = !paused && todoist.available && (!todoist.connected || todoist.needsReconnect)
  return (
    <p className="text-sm text-muted">
      {words(props)}
      {toSettings && (
        <>
          {' '}
          <Button asChild variant="link">
            <a href="/settings">
              {todoist.needsReconnect ? 'Reconnect Todoist' : 'Connect Todoist'}
            </a>
          </Button>
        </>
      )}
    </p>
  )
}
