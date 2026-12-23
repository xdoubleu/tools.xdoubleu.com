import { act, fireEvent, render, screen } from '@testing-library/react'
import FeedBookmarkedItemsClient from '@/components/feeds/FeedBookmarkedItemsClient'

const mockUseFeeds = vi.fn()
const mockUseFeedItems = vi.fn()
const mockFetchPage = vi.fn()
vi.mock('@/hooks/useFeeds', () => ({
  useFeeds: () => mockUseFeeds(),
  useFeedItems: (...args: unknown[]) => mockUseFeedItems(...args),
  useFetchFeedItemsPage: () => mockFetchPage
}))

type FeedBookmarkButtonProps = { itemId: string }
vi.mock('@/components/feeds/FeedBookmarkButton', () => ({
  default: ({ itemId }: FeedBookmarkButtonProps) => <i data-testid={`star-${itemId}`} />
}))

const item = (id: string, title: string) => ({
  id,
  feedId: 'feed-1',
  title,
  sourceUrl: `https://example.com/${id}`,
  publishedAt: '2026-10-20T10:00:00Z',
  bookmarked: true
})

describe('FeedBookmarkedItemsClient', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockUseFeeds.mockReturnValue({ data: { feeds: [{ id: 'feed-1', title: 'Blog', url: 'u' }] } })
    mockUseFeedItems.mockReturnValue({
      data: { items: [item('a', 'First'), item('b', 'Second')], hasMore: true },
      error: undefined,
      isLoading: false
    })
  })

  it('lists bookmarks ignoring the unread filter', () => {
    render(<FeedBookmarkedItemsClient />)
    expect(mockUseFeedItems).toHaveBeenCalledWith(undefined, true)
    expect(screen.getByRole('link', { name: 'First' })).toHaveAttribute(
      'href',
      'https://example.com/a'
    )
    expect(screen.getAllByText(/^Blog/)).toHaveLength(2)
    expect(screen.getByTestId('star-b')).toBeInTheDocument()
  })

  it('loads more', async () => {
    mockFetchPage.mockResolvedValue({ items: [item('c', 'Third')], hasMore: false })
    render(<FeedBookmarkedItemsClient />)
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Load more/i }))
    })
    expect(mockFetchPage).toHaveBeenCalledWith(2)
    expect(screen.getByText('Third')).toBeVisible()
  })

  it('shows loading, error and empty states', () => {
    mockUseFeedItems.mockReturnValue({ data: undefined, error: undefined, isLoading: true })
    const { rerender } = render(<FeedBookmarkedItemsClient />)
    expect(screen.getByRole('status')).toHaveTextContent('Loading saved items…')
    mockUseFeedItems.mockReturnValue({ data: undefined, error: new Error('x'), isLoading: false })
    rerender(<FeedBookmarkedItemsClient />)
    expect(screen.getByText('Failed to load saved items.')).toBeVisible()
    mockUseFeedItems.mockReturnValue({
      data: { items: [], hasMore: false },
      error: undefined,
      isLoading: false
    })
    rerender(<FeedBookmarkedItemsClient />)
    expect(screen.getByText('No saved items.')).toBeVisible()
  })
})
