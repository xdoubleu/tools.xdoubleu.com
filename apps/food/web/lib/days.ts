import { formatDate } from '@/lib/dates'

const WEEKDAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']

/** A day from an address or a form, as YYYY-MM-DD; undefined when it is none. */
export function readDay(value: string | null): string | undefined {
  if (!value || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return undefined
  try {
    return Temporal.PlainDate.from(value).toString()
  } catch {
    return undefined
  }
}

export const addDays = (day: string, days: number) =>
  Temporal.PlainDate.from(day).add({ days }).toString()

/** "Fri 28 Dec"; with the year when that isn't this one. */
export function dayLabel(day: string, today: string): string {
  const weekday = WEEKDAYS[Temporal.PlainDate.from(day).dayOfWeek - 1]
  return `${weekday} ${formatDate(day, new Date(`${today}T12:00`))}`
}
