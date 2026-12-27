import { fromInput, showDate, showDateTime, showTime, toInput } from '../lib/times'

describe('times', () => {
  it('keeps no time empty', () => {
    expect(fromInput('', 'Europe/London')).toBe('')
    expect(toInput('', 'Europe/London')).toBe('')
  })

  it.each([
    ['Europe/London', '2030-07-01T09:00', '1 Jul 2030, 09:00'],
    ['Europe/Brussels', '2030-07-01T10:00', '1 Jul 2030, 10:00'],
    ['America/New_York', '2030-07-01T04:00', '1 Jul 2030, 04:00']
  ])('is the same moment on the clock of %s', (zone, input, shown) => {
    const instant = '2030-07-01T08:00:00Z'
    expect(toInput(instant, zone)).toBe(input)
    expect(fromInput(input, zone)).toBe(instant)
    expect(showDateTime(instant, zone)).toBe(shown)
    expect(shown).toContain(`, ${showTime(instant, zone)}`)
  })

  it('takes the day from the visitor’s calendar', () => {
    expect(showDate('2030-07-01T23:30:00Z', 'Europe/Brussels')).toBe('2 Jul 2030')
    expect(showDate('2030-07-01T23:30:00Z', 'UTC')).toBe('1 Jul 2030')
  })

  it('refuses what is no time', () => {
    expect(() => fromInput('soon', 'UTC')).toThrow(RangeError)
  })
})
