import { formatDate } from '@/lib/dates'

const WEEKDAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
const DAY = 24 * 60 * 60 * 1000
const PLAIN_DAY = /^(\d{4})-(\d{2})-(\d{2})$/

const pad = (number: number) => String(number).padStart(2, '0')

/** The day at midnight UTC; invalid calendar days have no date. */
function dayOf(value: string): Date | undefined {
  const match = PLAIN_DAY.exec(value)
  if (!match) return undefined
  const [, year, month, day] = match
  const date = new Date(0)
  date.setUTCFullYear(Number(year), Number(month) - 1, Number(day))
  if (
    date.getUTCFullYear() !== Number(year) ||
    date.getUTCMonth() !== Number(month) - 1 ||
    date.getUTCDate() !== Number(day)
  ) {
    return undefined
  }
  return date
}

const textOf = (date: Date) =>
  `${String(date.getUTCFullYear()).padStart(4, '0')}-${pad(date.getUTCMonth() + 1)}-${pad(date.getUTCDate())}`

/** A day from an address or a form, as YYYY-MM-DD; undefined when it is none. */
export function readDay(value: string | null): string | undefined {
  const date = value ? dayOf(value) : undefined
  return date && textOf(date)
}

export const addDays = (day: string, days: number) => {
  const date = dayOf(day)
  if (!date) throw new RangeError(`Invalid day: ${day}`)
  return textOf(new Date(date.getTime() + days * DAY))
}

/** "Fri 28/12/2026". */
export function dayLabel(day: string, today: string): string {
  const date = dayOf(day)
  if (!date) throw new RangeError(`Invalid day: ${day}`)
  const weekday = WEEKDAYS[(date.getUTCDay() + 6) % 7]
  return `${weekday} ${formatDate(day, new Date(`${today}T12:00`))}`
}
