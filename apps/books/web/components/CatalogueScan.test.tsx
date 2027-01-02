import { act, render, screen } from '@testing-library/react'
import { CatalogueScan } from './CatalogueScan'

const router = vi.hoisted(() => ({
  state: 'idle',
  revalidate: vi.fn(async () => undefined)
}))
vi.mock('react-router', () => ({ useRevalidator: () => router }))

beforeEach(() => {
  vi.useFakeTimers()
  router.state = 'idle'
  router.revalidate.mockReset()
})

afterEach(() => vi.useRealTimers())

const advance = (ms: number) => act(() => vi.advanceTimersByTime(ms))

describe('CatalogueScan', () => {
  it('shows the count and reloads while the scan runs', () => {
    const { rerender } = render(
      <CatalogueScan scan={{ running: true, processed: 3, total: 10 }} timeZone="UTC" />
    )
    expect(screen.getByText('Looking books up… 3 of 10 books.')).toBeInTheDocument()
    const bar = screen.getByRole('progressbar')
    expect(bar).toHaveAttribute('aria-valuenow', '3')
    expect(bar).toHaveAttribute('aria-valuemax', '10')
    expect(bar).toHaveAttribute('aria-valuetext', '3 of 10 books')

    advance(1000)
    expect(router.revalidate).toHaveBeenCalledTimes(1)
    router.state = 'loading'
    advance(1000)
    expect(router.revalidate).toHaveBeenCalledTimes(1)
    router.state = 'idle'
    advance(1000)
    expect(router.revalidate).toHaveBeenCalledTimes(2)

    rerender(<CatalogueScan scan={{ running: false }} timeZone="UTC" />)
    expect(screen.getByText('Never done.')).toBeInTheDocument()
    advance(1000)
    expect(router.revalidate).toHaveBeenCalledTimes(2)
  })

  it('says it is busy before counts, and when it last finished', () => {
    const { rerender } = render(<CatalogueScan scan={{ running: true }} timeZone="UTC" />)
    expect(screen.getByText(/Busy now\./)).toBeInTheDocument()
    expect(screen.queryByRole('progressbar')).not.toBeInTheDocument()

    rerender(
      <CatalogueScan scan={{ running: false, lastRun: '2029-06-14T10:00:00Z' }} timeZone="UTC" />
    )
    expect(screen.getByText('Last done 14/06/2029, 10:00.')).toBeInTheDocument()
  })
})
