import { formatDate } from '@/lib/dates'

export const PRIORITIES = [
  { value: 0, label: 'No priority' },
  { value: 4, label: 'P1 · Urgent' },
  { value: 3, label: 'P2 · High' },
  { value: 2, label: 'P3 · Medium' },
  { value: 1, label: 'P4 · Low' }
] as const

/** The shortcut for a stored priority: 4 (urgent) is p1, 1 (low) is p4, 0 has none. */
export function priorityShortcut(priority: number): string {
  return priority > 0 ? `P${5 - priority}` : ''
}

/** "Today", "Tomorrow", "Yesterday" or a short date; '' for none. */
export function dueLabel(due: string, today: string): string {
  if (!due) return ''
  const diff = Math.round((Date.parse(due) - Date.parse(today)) / 86_400_000)
  if (diff === 0) return 'Today'
  if (diff === 1) return 'Tomorrow'
  if (diff === -1) return 'Yesterday'
  return formatDate(due)
}

export interface TextPart {
  text: string
  /** True for a `#project`, `@label`, `p1`-`p4` or `!deadline` shortcut. */
  token: boolean
}

const SHORTCUT = /(^|\s)([#@!]\S+|p[1-4])(?=\s|$)/gi

/** Splits quick-add text so the shortcut words can be highlighted. */
export function splitQuickAdd(text: string): TextPart[] {
  const parts: TextPart[] = []
  let at = 0
  for (const match of text.matchAll(SHORTCUT)) {
    const start = match.index + match[1].length
    if (start > at) parts.push({ text: text.slice(at, start), token: false })
    parts.push({ text: match[2], token: true })
    at = start + match[2].length
  }
  if (at < text.length) parts.push({ text: text.slice(at), token: false })
  return parts
}

/** The calendar day `days` after `date` (YYYY-MM-DD). */
export function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}

/** Horizontal travel, in px, that commits a swipe. */
export const SWIPE_THRESHOLD = 80

export type SwipeAction = 'complete' | 'reschedule' | null

/** Right completes, left moves to tomorrow; shorter travel does nothing. */
export function swipeAction(dx: number): SwipeAction {
  if (dx >= SWIPE_THRESHOLD) return 'complete'
  if (dx <= -SWIPE_THRESHOLD) return 'reschedule'
  return null
}
