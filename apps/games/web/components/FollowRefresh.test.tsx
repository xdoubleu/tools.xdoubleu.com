import { act, render } from '@testing-library/react'
import { FollowRefresh } from './FollowRefresh'

const pressed = vi.fn()
let hidden = false

beforeEach(() => {
  vi.useFakeTimers()
  pressed.mockReset()
  hidden = false
  Object.defineProperty(document, 'hidden', { get: () => hidden, configurable: true })
  document.body.innerHTML =
    '<form id="refresh"><button name="intent" value="refresh">Refresh</button></form>'
  document.addEventListener('submit', (event) => {
    event.preventDefault()
    pressed(event.submitter?.getAttribute('value'))
  })
})

afterEach(() => {
  vi.useRealTimers()
  document.body.innerHTML = ''
})

describe('FollowRefresh', () => {
  it('presses Refresh every minute', () => {
    render(<FollowRefresh />)
    act(() => vi.advanceTimersByTime(59_000))
    expect(pressed).not.toHaveBeenCalled()
    act(() => vi.advanceTimersByTime(1_000))
    expect(pressed).toHaveBeenCalledExactlyOnceWith('refresh')
  })

  it('waits while nobody looks, and skips a page without the refresh form', () => {
    render(<FollowRefresh />)
    hidden = true
    act(() => vi.advanceTimersByTime(60_000))
    expect(pressed).not.toHaveBeenCalled()
    hidden = false
    document.body.innerHTML = ''
    act(() => vi.advanceTimersByTime(60_000))
    expect(pressed).not.toHaveBeenCalled()
  })
})
