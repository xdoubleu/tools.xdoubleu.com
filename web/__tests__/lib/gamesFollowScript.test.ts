import { readFileSync } from 'node:fs'

const script = readFileSync('public/games-follow.js', 'utf8')

const pressed = vi.fn()
let hidden = false

beforeAll(() => {
  vi.useFakeTimers()
  Object.defineProperty(document, 'hidden', { get: () => hidden, configurable: true })
  document.body.innerHTML =
    '<form id="refresh"><button name="intent" value="refresh">Refresh</button></form>'
  document.addEventListener('submit', (event) => {
    event.preventDefault()
    pressed(event.submitter?.getAttribute('value'))
  })
  new Function(script)()
})

afterAll(() => {
  vi.useRealTimers()
})

beforeEach(() => {
  pressed.mockReset()
  hidden = false
})

describe('public/games-follow.js', () => {
  it('presses Refresh every minute', () => {
    vi.advanceTimersByTime(59_000)
    expect(pressed).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1_000)
    expect(pressed).toHaveBeenCalledExactlyOnceWith('refresh')
  })

  it('waits while nobody looks', () => {
    hidden = true
    vi.advanceTimersByTime(60_000)
    expect(pressed).not.toHaveBeenCalled()
  })
})
