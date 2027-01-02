import { act, render, screen } from '@testing-library/react'
import { renderToString } from 'react-dom/server'
import type { Freshness } from '../lib/games.server'

const polled = vi.hoisted(() => ({
  fetchRefreshState: vi.fn(),
  reloadPage: vi.fn()
}))
vi.mock('../lib/refreshState', () => ({
  REFRESH_POLL_MS: 2_000,
  fetchRefreshState: polled.fetchRefreshState,
  reloadPage: polled.reloadPage
}))

import { RefreshForm } from './RefreshForm'

const freshness = (overrides: Partial<Freshness> = {}): Freshness => ({
  running: false,
  failed: false,
  processed: 0,
  total: 0,
  connected: true,
  lastSyncedAt: '2029-12-27T10:00:00Z',
  ...overrides
})

const wait = () => act(async () => vi.advanceTimersByTimeAsync(2_000))

beforeEach(() => {
  vi.useFakeTimers()
  polled.fetchRefreshState.mockReset()
  polled.reloadPage.mockReset()
  Object.defineProperty(document, 'hidden', { get: () => false, configurable: true })
})

afterEach(() => {
  vi.useRealTimers()
})

describe('RefreshForm', () => {
  it('shows a progress bar and counts on the server, with meta refresh as the fallback', () => {
    const html = renderToString(
      <RefreshForm
        freshness={freshness({ running: true, processed: 1, total: 3 })}
        timeZone="Europe/Brussels"
      />
    )
    expect(html).toContain('http-equiv="refresh"')
    expect(html).toContain('Getting your games from Steam… 1 of 3 games')
    expect(html).toContain('role="progressbar"')
    expect(html).toContain('aria-valuenow="1"')
    expect(html).toContain('aria-valuemax="3"')
    expect(html).toContain('aria-valuetext="1 of 3 games"')
  })

  it('says only that it is getting the games while the total is unknown', () => {
    const html = renderToString(
      <RefreshForm freshness={freshness({ running: true })} timeZone="Europe/Brussels" />
    )
    expect(html).toContain('Getting your games from Steam…')
    expect(html).not.toContain('role="progressbar"')
  })

  it('polls the progress once hydrated and reloads when done', async () => {
    polled.fetchRefreshState
      .mockResolvedValueOnce({ running: true, failed: false, processed: 2, total: 3 })
      .mockResolvedValueOnce({
        running: false,
        failed: false,
        processed: 3,
        total: 3,
        lastSyncedAt: '2029-12-27T10:05:00Z'
      })
    render(
      <RefreshForm
        freshness={freshness({ running: true, processed: 1, total: 3 })}
        timeZone="Europe/Brussels"
      />
    )
    expect(document.querySelector('meta[http-equiv="refresh"]')).toBeNull()
    expect(screen.getByRole('progressbar', { name: 'Steam refresh progress' })).toHaveAttribute(
      'aria-valuenow',
      '1'
    )

    await wait()
    expect(polled.fetchRefreshState).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('status')).toHaveTextContent('2 of 3 games')
    expect(screen.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '2')
    expect(polled.reloadPage).not.toHaveBeenCalled()

    await wait()
    expect(polled.fetchRefreshState).toHaveBeenCalledTimes(2)
    expect(screen.getByRole('status')).toHaveTextContent('Last refresh: 27/12/2029, 11:05')
    expect(polled.reloadPage).toHaveBeenCalledOnce()
  })

  it('does not update or reload after unmounting during a poll', async () => {
    let resolve: (value: unknown) => void = () => undefined
    polled.fetchRefreshState.mockImplementation(
      () =>
        new Promise<unknown>((done) => {
          resolve = (value) => done(value)
        })
    )
    const { unmount } = render(
      <RefreshForm
        freshness={freshness({ running: true, processed: 1, total: 3 })}
        timeZone="Europe/Brussels"
      />
    )
    await wait()
    expect(polled.fetchRefreshState).toHaveBeenCalledOnce()
    unmount()
    resolve({ running: false, failed: false, processed: 3, total: 3 })
    await act(async () => Promise.resolve())
    expect(polled.reloadPage).not.toHaveBeenCalled()
  })

  it('keeps polling after a failed poll, and skips while the page is hidden', async () => {
    let hidden = true
    Object.defineProperty(document, 'hidden', { get: () => hidden, configurable: true })
    polled.fetchRefreshState.mockRejectedValue(new Error('down'))
    render(
      <RefreshForm
        freshness={freshness({ running: true, processed: 1, total: 3 })}
        timeZone="Europe/Brussels"
      />
    )
    await wait()
    expect(polled.fetchRefreshState).not.toHaveBeenCalled()

    hidden = false
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
      await vi.advanceTimersByTimeAsync(0)
    })
    expect(polled.fetchRefreshState).toHaveBeenCalledOnce()
    expect(screen.getByRole('status')).toHaveTextContent('1 of 3 games')
  })

  it('shows a failure, or asks to connect Steam', () => {
    const failed = renderToString(
      <RefreshForm freshness={freshness({ failed: true })} timeZone="Europe/Brussels" />
    )
    expect(failed).toContain('The last refresh failed.')
    const missing = renderToString(
      <RefreshForm freshness={freshness({ connected: false })} timeZone="Europe/Brussels" />
    )
    expect(missing).toContain('Connect Steam in Connections')
  })
})
