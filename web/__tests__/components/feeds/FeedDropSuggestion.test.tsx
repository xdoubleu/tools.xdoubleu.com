import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import FeedDropSuggestion from '@/components/feeds/FeedDropSuggestion'
import { create } from '@bufbuild/protobuf'
import { DropSuggestionSchema } from '@/lib/gen/feeds/v1/feeds_pb'

const mockDelete = vi.fn()
const mockDismiss = vi.fn()
vi.mock('@/hooks/useFeedDropSuggestions', () => ({
  useDismissDropSuggestion: () => mockDismiss
}))
vi.mock('@/hooks/useFeeds', () => ({
  useDeleteFeed: () => mockDelete
}))

const failing = create(DropSuggestionSchema, {
  feedId: 'feed-1',
  feedTitle: 'Dead blog',
  feedUrl: 'https://dead.example.com/feed.xml',
  reason: 'failing',
  consecutiveFailures: 80,
  lastError: 'HTTP 404',
  itemCount: 0,
  dismissedCount: 0
})

const noisy = create(DropSuggestionSchema, {
  feedId: 'feed-2',
  feedTitle: '',
  feedUrl: 'https://noisy.example.com/feed.xml',
  reason: 'dismissed',
  consecutiveFailures: 0,
  lastError: '',
  itemCount: 20,
  dismissedCount: 19
})

describe('FeedDropSuggestion', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockDelete.mockResolvedValue(undefined)
    mockDismiss.mockResolvedValue(undefined)
  })

  it('explains why the feed is suggested', () => {
    const { unmount } = render(<FeedDropSuggestion suggestion={failing} />)
    expect(screen.getByText(/Dead blog/)).toHaveTextContent(
      'failed to update 80 times in a row: HTTP 404'
    )
    unmount()
    render(<FeedDropSuggestion suggestion={noisy} />)
    expect(screen.getByText(/noisy\.example\.com/)).toHaveTextContent(
      'you dismissed 19 of its 20 recent items'
    )
  })

  it('omits the error when the failing feed has none', () => {
    render(
      <FeedDropSuggestion
        suggestion={create(DropSuggestionSchema, { ...failing, lastError: '' })}
      />
    )
    expect(screen.getByText(/Dead blog/)).toHaveTextContent('in a row')
    expect(screen.getByText(/Dead blog/)).not.toHaveTextContent(':')
  })

  it('removes the feed only when asked to', async () => {
    render(<FeedDropSuggestion suggestion={failing} />)
    expect(mockDelete).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Remove feed' }))
    await waitFor(() => expect(mockDelete).toHaveBeenCalledWith('feed-1'))
  })

  it('keeps the feed by dismissing the suggestion', async () => {
    render(<FeedDropSuggestion suggestion={noisy} />)
    fireEvent.click(screen.getByRole('button', { name: 'Keep' }))
    await waitFor(() => expect(mockDismiss).toHaveBeenCalledWith('feed-2'))
    expect(mockDelete).not.toHaveBeenCalled()
  })

  it('reports a failed removal', async () => {
    mockDelete.mockRejectedValue(new Error('boom'))
    render(<FeedDropSuggestion suggestion={failing} />)
    fireEvent.click(screen.getByRole('button', { name: 'Remove feed' }))
    expect(await screen.findByText('Removing the feed failed. Please try again.')).toBeVisible()
  })

  it('reports a failed dismissal', async () => {
    mockDismiss.mockRejectedValue(new Error('boom'))
    render(<FeedDropSuggestion suggestion={failing} />)
    fireEvent.click(screen.getByRole('button', { name: 'Keep' }))
    expect(
      await screen.findByText('Dismissing the suggestion failed. Please try again.')
    ).toBeVisible()
  })
})
