type TimeZoneNoteProps = { timeZone: string }

export function TimeZoneNote({ timeZone }: TimeZoneNoteProps) {
  return <p className="text-xs text-muted">Times are in the {timeZone} time zone.</p>
}
