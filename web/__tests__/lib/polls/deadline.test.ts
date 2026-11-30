import { deadlineInputValue, deadlineInstant } from '@/lib/polls/deadline'

describe('deadline', () => {
  it('keeps empty empty', () => {
    expect(deadlineInstant('')).toBe('')
    expect(deadlineInputValue('')).toBe('')
  })

  it('round-trips through the local input value', () => {
    const iso = new Date('2030-05-06T07:08').toISOString()
    expect(deadlineInputValue(iso)).toBe('2030-05-06T07:08')
    expect(deadlineInstant('2030-05-06T07:08')).toBe(iso)
  })
})
