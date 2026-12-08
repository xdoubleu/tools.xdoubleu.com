import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import FeedDropSuggestionsCard from '@/components/feeds/FeedDropSuggestionsCard'

const mockUseSuggestions = vi.fn()
const mockDelete = vi.fn()
const mockDismiss = vi.fn()
vi.mock('@/hooks/useFeedDropSuggestions', () => ({
  useDropSuggestions: () => mockUseSuggestions(),
  useDismissDropSuggestion: () => mockDismiss
}))
vi.mock('@/hooks/useFeeds', () => ({
  useDeleteFeed: () => mockDelete
}))

const suggestions = [
  {
    feedId: 'feed-1',
    feedTitle: 'Dead blog',
    feedUrl: 'https://dead.example.com/feed.xml',
    reason: 'failing',
    consecutiveFailures: 80,
    lastError: 'HTTP 404',
    itemCount: 0,
    dismissedCount: 0
  },
  {
    feedId: 'feed-2',
    feedTitle: '',
    feedUrl: 'https://noisy.example.com/feed.xml',
    reason: 'dismissed',
    consecutiveFailures: 0,
    lastError: '',
    itemCount: 20,
    dismissedCount: 19
  }
]

const rows = () => screen.queryAllByRole('listitem')
const rowButton = (index: number, name: string) =>
  within(rows()[index]!).getByRole('button', { name })

describe('FeedDropSuggestionsCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockUseSuggestions.mockReturnValue({ data: { suggestions } })
    mockDelete.mockResolvedValue(undefined)
    mockDismiss.mockResolvedValue(undefined)
  })

  it('renders nothing without suggestions', () => {
    mockUseSuggestions.mockReturnValue({ data: undefined })
    const { container } = render(<FeedDropSuggestionsCard />)
    expect(container).toBeEmptyDOMElement()
  })

  it('explains why each feed is suggested', () => {
    render(<FeedDropSuggestionsCard />)
    expect(screen.getByText(/Dead blog/)).toHaveTextContent(
      'failed to update 80 times in a row: HTTP 404'
    )
    expect(screen.getByText(/noisy\.example\.com/)).toHaveTextContent(
      'you dismissed 19 of its 20 recent items'
    )
  })

  it('omits the error when the failing feed has none', () => {
    mockUseSuggestions.mockReturnValue({
      data: { suggestions: [{ ...suggestions[0], lastError: '' }] }
    })
    render(<FeedDropSuggestionsCard />)
    expect(screen.getByText(/Dead blog/)).toHaveTextContent('in a row')
    expect(screen.getByText(/Dead blog/)).not.toHaveTextContent(':')
  })

  it('removes the feed only when asked to', async () => {
    render(<FeedDropSuggestionsCard />)
    expect(mockDelete).not.toHaveBeenCalled()
    fireEvent.click(rowButton(0, 'Remove feed'))
    await waitFor(() => expect(mockDelete).toHaveBeenCalledWith('feed-1'))
  })

  it('keeps the feed by dismissing the suggestion', async () => {
    render(<FeedDropSuggestionsCard />)
    fireEvent.click(rowButton(1, 'Keep'))
    await waitFor(() => expect(mockDismiss).toHaveBeenCalledWith('feed-2'))
    expect(mockDelete).not.toHaveBeenCalled()
  })

  it('reports a failed removal', async () => {
    mockDelete.mockRejectedValue(new Error('boom'))
    render(<FeedDropSuggestionsCard />)
    fireEvent.click(rowButton(0, 'Remove feed'))
    expect(await screen.findByText('Removing the feed failed. Please try again.')).toBeVisible()
  })

  it('reports a failed dismissal', async () => {
    mockDismiss.mockRejectedValue(new Error('boom'))
    render(<FeedDropSuggestionsCard />)
    fireEvent.click(rowButton(0, 'Keep'))
    expect(
      await screen.findByText('Dismissing the suggestion failed. Please try again.')
    ).toBeVisible()
  })
})
