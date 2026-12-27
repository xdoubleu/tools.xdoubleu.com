import { readFileSync } from 'node:fs'

const script = readFileSync('public/trains-journey.js', 'utf8')

const page = (text: string, updated: string, live = true) =>
  `<p id="journey-updated">${updated}</p><div id="journey"${live ? ' data-live="true"' : ''}>${text}</div>`

const answer = vi.fn<() => Promise<Pick<Response, 'ok' | 'status' | 'text'>>>()
const says = (html: string, status = 200) =>
  answer.mockResolvedValue({ ok: status === 200, status, text: async () => html })
const shown = () => document.body.textContent
const wait = () => vi.advanceTimersByTimeAsync(30_000)

let hidden = false

beforeAll(() => {
  vi.useFakeTimers()
  vi.stubGlobal('fetch', answer)
  Object.defineProperty(document, 'hidden', { get: () => hidden, configurable: true })
  new Function(script)()
})

afterAll(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

beforeEach(() => {
  answer.mockReset()
  hidden = false
  document.body.innerHTML = page('on time', '10:00')
})

describe('public/trains-journey.js', () => {
  it('takes over what changed, and leaves what did not', async () => {
    const journey = document.getElementById('journey')
    says(page('on time', '10:01'))
    await wait()
    expect(shown()).toBe('10:01on time')
    expect(document.getElementById('journey')).toBe(journey)

    says(page('delayed', '10:02'))
    await wait()
    expect(shown()).toBe('10:02delayed')
  })

  it('stops once the journey is over', async () => {
    says(page('arrived', '10:01', false))
    await wait()
    await wait()
    expect(shown()).toBe('10:01arrived')
    expect(answer).toHaveBeenCalledTimes(1)
  })

  it('waits while nobody looks, and catches up right after', async () => {
    hidden = true
    await wait()
    expect(answer).not.toHaveBeenCalled()

    hidden = false
    says(page('delayed', '10:05'))
    document.dispatchEvent(new Event('visibilitychange'))
    await vi.advanceTimersByTimeAsync(0)
    expect(shown()).toBe('10:05delayed')
  })

  it('says once that it could not update, and goes on trying', async () => {
    says('', 500)
    await wait()
    says('<h1>Sign in</h1>')
    await wait()
    expect(shown()).toBe('10:00 Could not update since.on time')

    says(page('on time', '10:03'))
    await wait()
    expect(shown()).toBe('10:03on time')
  })
})
