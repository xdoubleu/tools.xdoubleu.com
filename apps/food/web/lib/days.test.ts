import { addDays, dayLabel, readDay } from './days'

describe('days', () => {
  it('reads only real calendar days from an address or a form', () => {
    expect(readDay('2029-12-28')).toBe('2029-12-28')
    expect(readDay('2029-02-29')).toBeUndefined()
    expect(readDay('2029-13-01')).toBeUndefined()
    expect(readDay('soon')).toBeUndefined()
    expect(readDay(null)).toBeUndefined()
  })

  it('adds days across months and years', () => {
    expect(addDays('2029-12-28', 4)).toBe('2030-01-01')
    expect(addDays('2029-12-28', -7)).toBe('2029-12-21')
  })

  it('labels a day with its weekday', () => {
    expect(dayLabel('2029-12-28', '2029-12-28')).toBe('Fri 28/12/2029')
    expect(dayLabel('2030-01-01', '2029-12-28')).toBe('Tue 01/01/2030')
  })
})
