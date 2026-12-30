import { formatDateTime } from './dates'

describe('formatDateTime', () => {
  it('prints the day before the month', () => {
    expect(formatDateTime(new Date(2026, 0, 2, 3, 4))).toBe('02/01/2026, 03:04')
    expect(formatDateTime('2026-12-27T23:30:00Z')).toMatch(/^\d{2}\/12\/2026, \d{2}:\d{2}$/)
  })

  it('returns an empty string for empty or unparseable input', () => {
    expect(formatDateTime('')).toBe('')
    expect(formatDateTime('nope')).toBe('')
  })
})
