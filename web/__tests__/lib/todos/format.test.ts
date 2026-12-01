import {
  SWIPE_THRESHOLD,
  addDays,
  dueLabel,
  priorityShortcut,
  splitQuickAdd,
  swipeAction
} from '@/lib/todos/format'
import { localToday } from '@/lib/dates'

describe('todos format', () => {
  it('maps stored priority to shortcut', () => {
    expect(priorityShortcut(4)).toBe('P1')
    expect(priorityShortcut(1)).toBe('P4')
    expect(priorityShortcut(0)).toBe('')
  })

  it('labels due dates relative to today', () => {
    expect(dueLabel('', '2026-11-29')).toBe('')
    expect(dueLabel('2026-11-29', '2026-11-29')).toBe('Today')
    expect(dueLabel('2026-11-30', '2026-11-29')).toBe('Tomorrow')
    expect(dueLabel('2026-11-28', '2026-11-29')).toBe('Yesterday')
    expect(dueLabel('2026-12-05', '2026-11-29')).toBe('5 Dec')
  })

  it('splits shortcut tokens from plain text', () => {
    expect(splitQuickAdd('Pay rent #home @bills p1 tomorrow')).toEqual([
      { text: 'Pay rent ', token: false },
      { text: '#home', token: true },
      { text: ' ', token: false },
      { text: '@bills', token: true },
      { text: ' ', token: false },
      { text: 'p1', token: true },
      { text: ' tomorrow', token: false }
    ])
    expect(splitQuickAdd('plain')).toEqual([{ text: 'plain', token: false }])
    expect(splitQuickAdd('')).toEqual([])
  })

  it('formats the local day', () => {
    expect(localToday(new Date(2026, 0, 5))).toBe('2026-01-05')
  })
})

describe('swipe helpers', () => {
  it('adds days across month ends', () => {
    expect(addDays('2030-01-31', 1)).toBe('2030-02-01')
    expect(addDays('2030-03-01', -1)).toBe('2030-02-28')
  })

  it('maps travel to an action at the threshold', () => {
    expect(swipeAction(SWIPE_THRESHOLD)).toBe('complete')
    expect(swipeAction(-SWIPE_THRESHOLD)).toBe('reschedule')
    expect(swipeAction(SWIPE_THRESHOLD - 1)).toBeNull()
    expect(swipeAction(-SWIPE_THRESHOLD + 1)).toBeNull()
  })
})
