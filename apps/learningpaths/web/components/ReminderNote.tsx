interface ReminderNoteProps {
  paused: boolean
}

/** Where this path's reminders stand. */
export function ReminderNote({ paused }: ReminderNoteProps) {
  const words = paused
    ? 'This path is paused, so it has no reminders.'
    : 'This path’s next step appears in your “Learning paths” project in Todos, once no other path has a step of the same type open.'
  return <p className="text-sm text-muted">{words}</p>
}
