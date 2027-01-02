import { act, render, screen } from '@testing-library/react'
import { LiveJourney } from './LiveJourney'

const page = (text: string, updated: string, live = true) =>
  `<p id="journey-updated">${updated}</p><div id="journey" class="space-y-3"${live ? ' data-live="true"' : ''}>${text}</div>`

interface Answer {
  ok: boolean
  status: number
  text: () => Promise<string>
}

const answer = vi.fn<() => Promise<Answer>>()
const says = (html: string, status = 200) =>
  answer.mockResolvedValue({ ok: status === 200, status, text: async () => html })
const wait = () => act(async () => vi.advanceTimersByTimeAsync(30_000))

let hidden = false

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('fetch', answer)
  Object.defineProperty(document, 'hidden', { get: () => hidden, configurable: true })
  answer.mockReset()
  hidden = false
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function open(updated = '10:00', live = true) {
  render(
    <LiveJourney live={live} updated={updated}>
      <span>on time</span>
    </LiveJourney>
  )
}

describe('LiveJourney', () => {
  it('takes over what changed, and leaves what did not', async () => {
    open()
    const journey = document.getElementById('journey')
    says(page('on time', '10:01'))
    await wait()
    expect(screen.getByText('10:01')).toBeInTheDocument()
    expect(document.getElementById('journey')).toBe(journey)

    says(page('delayed', '10:02'))
    await wait()
    expect(document.getElementById('journey')?.textContent).toBe('delayed')
  })

  it('stops once the journey is over', async () => {
    open()
    says(page('arrived', '10:01', false))
    await wait()
    await wait()
    expect(document.getElementById('journey')?.textContent).toBe('arrived')
    expect(answer).toHaveBeenCalledTimes(1)
    expect(document.getElementById('journey')).not.toHaveAttribute('data-live')
  })

  it('waits while nobody looks, and catches up right after', async () => {
    open()
    hidden = true
    await wait()
    expect(answer).not.toHaveBeenCalled()
    hidden = false
    says(page('delayed', '10:05'))
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
      await vi.advanceTimersByTimeAsync(0)
    })
    expect(document.getElementById('journey')?.textContent).toBe('delayed')
  })

  it('says once that it could not update, and goes on trying', async () => {
    open()
    says('', 500)
    await wait()
    says('<h1>Sign in</h1>')
    await wait()
    expect(document.getElementById('journey-updated')?.textContent).toBe(
      '10:00 Could not update since.'
    )
    says(page('on time', '10:03'))
    await wait()
    expect(document.getElementById('journey-updated')?.textContent).toBe('10:03')
  })
})
