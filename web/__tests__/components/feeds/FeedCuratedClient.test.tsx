import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import FeedCuratedClient from '@/components/feeds/FeedCuratedClient'

const record = vi.fn()
const entry = (id: string) => ({
  item: { id, title: `T${id}`, categories: [] },
  source: 'Src',
  summary: 'Sum',
  why: 'Because'
})
let items = [entry('1'), entry('2')]

vi.mock('@/hooks/useCuratedFeed', () => ({
  useCuratedFeed: () => ({ data: { items }, error: undefined, isLoading: false }),
  useRecordItemSignal: () => record
}))
vi.mock('@/components/feeds/ArticleReaderDialog', () => ({ default: () => null }))

beforeEach(() => {
  record.mockReset()
  items = [entry('1'), entry('2')]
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

  it('shows an empty state', () => {
    items = []
    render(<FeedCuratedClient />)
    expect(screen.getByText('Nothing to read right now.')).toBeTruthy()
  })
})
