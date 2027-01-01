import { fromInput } from '@platform/lib/times'
import type { Schemas } from './api.server'

export const MAX_OPTIONS = 40
const MORE = 3

/** What the form holds, as the browser sends it. */
export interface PollFields {
  title: string
  dates: string[]
  closesAt: string
  hideParticipants: boolean
}

type Invalid = { error: string }

/** Room for a few more dates. */
export function withMoreDates(fields: PollFields): PollFields {
  const empty = Array.from({ length: MORE }, () => '')
  return { ...fields, dates: [...fields.dates, ...empty].slice(0, MAX_OPTIONS) }
}

/** Room for more dates, without the one at `index`. */
export function withoutDate(fields: PollFields, index: number): PollFields {
  if (index < 0 || index >= fields.dates.length) return fields
  return { ...fields, dates: fields.dates.filter((_, i) => i !== index) }
}

export const EMPTY_POLL = withMoreDates({
  title: '',
  dates: [],
  closesAt: '',
  hideParticipants: false
})

export function readPollFields(form: FormData): PollFields {
  const texts = (key: string) => form.getAll(key).filter((v) => typeof v === 'string')
  return {
    title: (texts('title')[0] ?? '').trim(),
    dates: texts('date').slice(0, MAX_OPTIONS),
    closesAt: texts('closes-at')[0] ?? '',
    hideParticipants: form.has('hide-participants')
  }
}

/** The poll to create, or what is wrong with the form. Empty dates don't count. */
export function newPoll(fields: PollFields, timeZone: string): Schemas['NewPollBody'] | Invalid {
  const { title, dates, hideParticipants } = fields
  const filled = dates.filter((date) => date !== '')
  if (!title) return { error: 'Give the poll a title.' }
  if (filled.length === 0) return { error: 'Add at least one date and time.' }
  try {
    const options = filled.map((date) => fromInput(date, timeZone))
    if (new Set(options).size !== options.length) {
      return { error: 'Each date must be different.' }
    }
    return {
      title,
      options,
      closesAt: fromInput(fields.closesAt, timeZone) || undefined,
      hideParticipants
    }
  } catch {
    return { error: 'One of the dates is not a date and time.' }
  }
}
