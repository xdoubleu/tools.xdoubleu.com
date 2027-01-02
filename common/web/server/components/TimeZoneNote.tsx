type TimeZoneNoteProps = { timeZone: string }

/** Says on which clock the page's times are; every page that shows or asks for a time has it. */
export function TimeZoneNote({ timeZone }: TimeZoneNoteProps) {
  return (
    <p className="text-sm text-muted">
      {`Times are in the ${timeZone} time zone.`}
      <noscript> Turn on JavaScript to use your own.</noscript>
    </p>
  )
}
