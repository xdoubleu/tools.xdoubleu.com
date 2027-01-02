import {
  EMPTY_POLL,
  MAX_OPTIONS,
  newPoll,
  readPollFields,
  withMoreDates,
  withoutDate
} from './newPoll'

const filled = { ...EMPTY_POLL, title: 'Dinner', dates: ['2030-01-05T19:00', ''] }

describe('newPoll', () => {
  it('leaves out empty dates and keeps the rest as instants', () => {
    expect(newPoll({ ...filled, closesAt: '2030-01-01T12:00' }, 'Europe/London')).toEqual({
      title: 'Dinner',
      options: ['2030-01-05T19:00:00Z'],
      closesAt: '2030-01-01T12:00:00Z',
      hideParticipants: false
    })
  })

  it.each([
    ['no title', { title: '' }, 'title'],
    ['no dates', { dates: ['', ''] }, 'at least one'],
    ['the same date twice', { dates: ['2030-01-05T19:00', '2030-01-05T19:00'] }, 'different'],
    ['a date that is none', { dates: ['soon'] }, 'not a date'],
    ['a deadline that is none', { closesAt: 'soon' }, 'not a date']
  ])('refuses %s', (_, change, message) => {
    const poll = newPoll({ ...filled, ...change }, 'Europe/London')
    expect('error' in poll && poll.error).toContain(message)
  })
})

describe('withMoreDates', () => {
  it('stops at the most a poll can have', () => {
    let fields = filled
    for (let i = 0; i < MAX_OPTIONS; i++) fields = withMoreDates(fields)
    expect(fields.dates).toHaveLength(MAX_OPTIONS)
  })
})

describe('readPollFields', () => {
  it('reads a form that sends nothing as empty', () => {
    expect(readPollFields(new FormData())).toEqual({
      title: '',
      dates: [],
      closesAt: '',
      hideParticipants: false
    })
  })
})

describe('withoutDate', () => {
  it('removes only the date at that place, keeping the rest of the form', () => {
    expect(withoutDate({ ...filled, dates: ['a', 'b', 'c'] }, 1)).toEqual({
      ...filled,
      dates: ['a', 'c']
    })
  })

  it('leaves the fields alone when there is no such date', () => {
    expect(withoutDate(filled, 9)).toBe(filled)
    expect(withoutDate(filled, -1)).toBe(filled)
  })
})
