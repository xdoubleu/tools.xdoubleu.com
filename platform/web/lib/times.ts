import { formatDate } from '@/lib/dates'

// Times are saved and sent as instants. Only here do they become a time on the
// visitor's clock, and back.

const onClock = (instant: string, timeZone: string) =>
  Temporal.Instant.from(instant).toZonedDateTimeISO(timeZone)

/** "11 Nov 2026" on the visitor's calendar; the year is dropped in the current year. */
export function showDate(instant: string, timeZone: string): string {
  return formatDate(onClock(instant, timeZone).toPlainDate().toString())
}

/** "14:30" on the visitor's clock. */
export function showTime(instant: string, timeZone: string): string {
  return onClock(instant, timeZone).toPlainTime().toString({ smallestUnit: 'minute' })
}

/** "11 Nov 2026, 14:30" on the visitor's clock. */
export function showDateTime(instant: string, timeZone: string): string {
  return `${showDate(instant, timeZone)}, ${showTime(instant, timeZone)}`
}

/** An instant as the value of a datetime-local input; empty stays empty. */
export function toInput(instant: string, timeZone: string): string {
  if (!instant) return ''
  return onClock(instant, timeZone).toPlainDateTime().toString({ smallestUnit: 'minute' })
}

/** What a datetime-local input sent, as an instant; empty stays empty. Throws a RangeError on anything else. */
export function fromInput(local: string, timeZone: string): string {
  if (!local) return ''
  return Temporal.PlainDateTime.from(local).toZonedDateTime(timeZone).toInstant().toString()
}
