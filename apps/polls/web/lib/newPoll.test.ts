import { EMPTY_POLL, MAX_OPTIONS, newPoll, readPollFields, withMoreDates } from './newPoll'

const filled = { ...EMPTY_POLL, title: 'Dinner', dates: ['2030-01-05T19:00', ''] }

describe('newPoll', () => {
  it('leaves out empty dates and keeps the rest as instants', () => {
    expect(newPoll({ ...filled, closesAt: '2030-01-01T12:00' })).toEqual({
      title: 'Dinner',
      optionStartsAt: [new Date('2030-01-05T19:00').toISOString()],
      closesAt: new Date('2030-01-01T12:00').toISOString(),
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
    const poll = newPoll({ ...filled, ...change })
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
