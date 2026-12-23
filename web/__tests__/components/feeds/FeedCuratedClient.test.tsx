import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import FeedCuratedClient from '@/components/feeds/FeedCuratedClient'

const record = vi.fn()
const track = vi.hoisted(() => vi.fn())

const entry = (id: string) => ({
  item: { id, title: `T${id}`, categories: [], publishedAt: '', bookmarked: false, expiresAt: '' },
  source: 'Src',
  summary: 'Sum',
  why: 'Because'
})
let items = [entry('1'), entry('2')]
let hasMore = false

const fetchPage = vi.fn()
vi.mock('@/hooks/useFeeds', () => ({
  usePrefetchFeedBodies: vi.fn(),
  useUpdateItem: () => vi.fn()
}))
vi.mock('@/hooks/useCuratedFeed', () => ({
  useCuratedFeed: () => ({ data: { items, hasMore }, error: undefined, isLoading: false }),
  useFetchCuratedPage: () => fetchPage,
  useRecordItemSignal: () => record
}))
vi.mock('@/lib/analytics', () => ({ track }))

type ArticleReaderDialogProps = { onMarkRead: () => void }
vi.mock('@/components/feeds/ArticleReaderDialog', () => ({
  default: ({ onMarkRead }: ArticleReaderDialogProps) => (
    <button type="button" onClick={onMarkRead}>
      mark-read
    </button>
  )
}))

beforeEach(() => {
  record.mockReset()
  items = [entry('1'), entry('2')]
  hasMore = false
  fetchPage.mockReset()
})

describe('FeedCuratedClient', () => {
  it('shows source, summary and why', () => {
    render(<FeedCuratedClient />)
    expect(screen.getAllByText('Src')).toHaveLength(2)
    expect(screen.getAllByText('Because')).toHaveLength(2)
  })

  it('records an open on read', () => {
    render(<FeedCuratedClient />)
    fireEvent.click(screen.getAllByRole('button', { name: 'Read' })[0])
    expect(record).toHaveBeenCalledWith('1', 'opened')
  })

  it('tracks a read from the reader', () => {
    render(<FeedCuratedClient />)
    fireEvent.click(screen.getAllByRole('button', { name: 'mark-read' })[0])
    expect(track).toHaveBeenCalledWith('feeds_item_signal', { kind: 'read' })
  })

  it('undo restores the card without sending a signal', () => {
    render(<FeedCuratedClient />)
    fireEvent.click(screen.getAllByRole('button', { name: 'Dismiss' })[0])
    expect(screen.queryByText('T1')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(screen.getByText('T1')).toBeTruthy()
    expect(record).not.toHaveBeenCalled()
  })

  it('sends the dismissal when the next one replaces the toast', () => {
    render(<FeedCuratedClient />)
    fireEvent.click(screen.getAllByRole('button', { name: 'Dismiss' })[0])
    fireEvent.click(screen.getAllByRole('button', { name: 'Dismiss' })[0])
    expect(record).toHaveBeenCalledWith('1', 'dismissed')
  })

  it('dismisses on a swipe', () => {
    render(<FeedCuratedClient />)
    const surface = screen.getAllByTestId('swipe-surface')[0]
    fireEvent.pointerDown(surface, { pointerType: 'touch', clientX: 0, clientY: 0 })
    fireEvent.pointerMove(surface, { pointerType: 'touch', clientX: 150, clientY: 0 })
    fireEvent.pointerUp(surface, { pointerType: 'touch' })
    expect(screen.queryByText('T1')).toBeNull()
  })

  const swipe = (dx: number, dy: number, type = 'touch') => {
    const surface = screen.getAllByTestId('swipe-surface')[0]
    fireEvent.pointerDown(surface, { pointerType: type, clientX: 0, clientY: 0 })
    fireEvent.pointerMove(surface, { pointerType: type, clientX: dx, clientY: dy })
    fireEvent.pointerUp(surface, { pointerType: type })
    return surface
  }

  it('keeps the card on a short swipe', () => {
    render(<FeedCuratedClient />)
    swipe(40, 0)
    expect(screen.getByText('T1')).toBeTruthy()
  })

  it('ignores a vertical scroll', () => {
    render(<FeedCuratedClient />)
    swipe(5, 80)
    expect(screen.getByText('T1')).toBeTruthy()
  })

  it('ignores a tiny move and mouse drags', () => {
    render(<FeedCuratedClient />)
    swipe(3, 3)
    swipe(200, 0, 'mouse')
    expect(screen.getByText('T1')).toBeTruthy()
  })

  it('swallows the click that ends a swipe', () => {
    render(<FeedCuratedClient />)
    const surface = swipe(40, 0)
    fireEvent.click(surface.querySelector('button')!)
    expect(record).not.toHaveBeenCalled()
  })

  it('cancels a swipe', () => {
    render(<FeedCuratedClient />)
    const surface = screen.getAllByTestId('swipe-surface')[0]
    fireEvent.pointerDown(surface, { pointerType: 'touch', clientX: 0, clientY: 0 })
    fireEvent.pointerMove(surface, { pointerType: 'touch', clientX: 50, clientY: 0 })
    fireEvent.pointerCancel(surface)
    expect(surface.style.transform).toBe('')
  })

  it('shows an empty state', () => {
    items = []
    render(<FeedCuratedClient />)
    expect(screen.getByText('Nothing to read right now.')).toBeTruthy()
  })

  it('loads the next page with the number already shown', async () => {
    hasMore = true
    fetchPage.mockResolvedValue({ items: [entry('3')], hasMore: false })
    render(<FeedCuratedClient />)
    fireEvent.click(screen.getByRole('button', { name: /load more/i }))
    expect(await screen.findByText('T3')).toBeTruthy()
    expect(fetchPage).toHaveBeenCalledWith(2)
  })

  it('shows the date and an expiry hint', () => {
    const soon = new Date(Date.now() + 1800_000).toISOString()
    items = [{ ...entry('1'), item: { ...entry('1').item, expiresAt: soon } }]
    render(<FeedCuratedClient />)
    expect(screen.getByText('Expires within the hour')).toBeTruthy()
  })
})
