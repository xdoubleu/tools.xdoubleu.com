import { act, fireEvent, render, screen, within } from '@testing-library/react'
import FeedHiddenItemsClient from '@/components/feeds/FeedHiddenItemsClient'
import { FilterRuleKind } from '@/lib/gen/feeds/v1/feeds_pb'

const mockUseFeeds = vi.fn()
vi.mock('@/hooks/useFeeds', () => ({ useFeeds: () => mockUseFeeds() }))

const mockUseExpired = vi.fn()
const mockFetchExpired = vi.fn()
vi.mock('@/hooks/useFeedExpiry', () => ({
  useExpiredFeedItems: (feedId?: string) => mockUseExpired(feedId),
  useFetchExpiredFeedItemsPage: () => mockFetchExpired
}))

const mockUseFiltered = vi.fn()
const mockFetchFiltered = vi.fn()
const mockRestore = vi.fn()
vi.mock('@/hooks/useFeedFilteredItems', () => ({
  useFilteredFeedItems: (feedId?: string) => mockUseFiltered(feedId),
  useFetchFilteredFeedItemsPage: () => mockFetchFiltered,
  useRestoreFeedItem: () => mockRestore
}))

const feeds = [
  { id: 'feed-1', title: 'Claude blog', url: 'https://claude.com/blog' },
  { id: 'feed-2', title: '', url: 'https://example.com/feed.xml' }
]
const expired = [
  {
    id: 'e-1',
    feedId: 'feed-1',
    title: 'Old launch post',
    sourceUrl: 'https://claude.com/blog/launch',
    categories: ['Product'],
    createdAt: '2026-10-20T10:00:00Z',
    expiredAt: '2026-10-27T10:00:00Z'
  }
]
const filtered = [
  {
    id: 'f-1',
    feedId: 'feed-1',
    title: 'New model launch',
    sourceUrl: 'https://claude.com/blog/new',
    categories: [],
    filteredAt: '2026-11-01T10:00:00Z',
    filterRule: { id: 'r-1', feedId: 'feed-1', kind: FilterRuleKind.CATEGORY, value: 'Product' }
  },
  {
    id: 'f-2',
    feedId: 'feed-2',
    title: 'A sponsored post',
    sourceUrl: 'https://example.com/sponsored',
    categories: [],
    filteredAt: '2026-08-30T10:00:00Z',
    filterRule: { id: 'r-2', feedId: '', kind: FilterRuleKind.TITLE, value: 'sponsored' }
  },
  {
    id: 'f-3',
    feedId: 'feed-2',
    title: 'Orphaned item',
    sourceUrl: 'https://example.com/orphan',
    categories: [],
    filteredAt: '2026-08-29T10:00:00Z',
    filterRule: undefined
  }
]
const ok = (items: unknown[], hasMore = false) => ({
  data: { items, hasMore },
  error: undefined,
  isLoading: false
})
const row = (title: string) => screen.getByText(title).closest('li')!

describe('FeedHiddenItemsClient', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockUseFeeds.mockReturnValue({ data: { feeds } })
    mockUseExpired.mockReturnValue(ok(expired))
    mockUseFiltered.mockReturnValue(ok(filtered))
    mockRestore.mockResolvedValue(undefined)
  })

  it('merges expired and filtered items, newest first, each with its reason', () => {
    render(<FeedHiddenItemsClient />)

    const titles = screen.getAllByRole('link').map((a) => a.textContent)
    expect(titles[0]).toBe('New model launch')
    expect(titles[1]).toBe('Old launch post')
    expect(titles[2]).toBe('A sponsored post')
    expect(titles[3]).toBe('Orphaned item')

    expect(row('Old launch post')).toHaveTextContent(/Arrived 20 Oct.*expired 27 Oct/)
    expect(row('New model launch')).toHaveTextContent('Category is Product · Claude blog')
    expect(row('New model launch')).toHaveTextContent(/Filtered 1 Nov/)
    expect(row('A sponsored post')).toHaveTextContent('Title contains sponsored · All feeds')
    expect(row('Orphaned item')).toHaveTextContent('Rule deleted')
    const link = within(row('Old launch post')).getByRole('link', { name: 'Old launch post' })
    expect(link).toHaveAttribute('href', 'https://claude.com/blog/launch')
  })

  it('starts on the feed it is given', () => {
    render(<FeedHiddenItemsClient initialFeedId="feed-1" />)
    expect(mockUseExpired).toHaveBeenCalledWith('feed-1')
    expect(mockUseFiltered).toHaveBeenCalledWith('feed-1')
  })

  it('narrows to a feed from the select', () => {
    render(<FeedHiddenItemsClient />)
    fireEvent.change(screen.getByLabelText('Filter by feed'), { target: { value: 'feed-2' } })
    expect(mockUseExpired).toHaveBeenLastCalledWith('feed-2')
    expect(mockUseFiltered).toHaveBeenLastCalledWith('feed-2')
  })

  it('labels a feed it no longer knows', () => {
    mockUseFeeds.mockReturnValue({ data: undefined })
    render(<FeedHiddenItemsClient />)
    expect(row('Old launch post')).toHaveTextContent('Unknown feed')
  })

  it('shows loading, error and empty states', () => {
    mockUseExpired.mockReturnValue({ data: undefined, error: undefined, isLoading: true })
    const { rerender } = render(<FeedHiddenItemsClient />)
    expect(screen.getByRole('status')).toHaveTextContent('Loading hidden items…')

    mockUseExpired.mockReturnValue({ data: undefined, error: new Error('x'), isLoading: false })
    rerender(<FeedHiddenItemsClient />)
    expect(screen.getByText('Failed to load hidden items.')).toBeVisible()

    mockUseExpired.mockReturnValue(ok([]))
    mockUseFiltered.mockReturnValue(ok([]))
    rerender(<FeedHiddenItemsClient />)
    expect(screen.getByText('No hidden items.')).toBeVisible()
  })

  it('restores an item and hides it at once', async () => {
    render(<FeedHiddenItemsClient />)
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Restore Old launch post' }))
    })
    expect(mockRestore).toHaveBeenCalledWith('e-1')
    expect(screen.queryByText('Old launch post', { selector: 'a' })).not.toBeInTheDocument()
    expect(screen.getByText('Restored “Old launch post” to the stream.')).toBeVisible()
  })

  it('reports a failed restore and lets the user retry', async () => {
    mockRestore.mockRejectedValueOnce(new Error('boom'))
    render(<FeedHiddenItemsClient />)
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Restore Old launch post' }))
    })
    expect(screen.getByText('Restoring failed. Please try again.')).toBeVisible()
    expect(screen.getByRole('button', { name: 'Restore Old launch post' })).toBeEnabled()
  })

  it('loads more from every list that has more', async () => {
    mockUseExpired.mockReturnValue(ok(expired, true))
    mockUseFiltered.mockReturnValue(ok(filtered, true))
    mockFetchExpired.mockResolvedValue({
      items: [{ ...expired[0], id: 'e-2', title: 'Older expired' }],
      hasMore: false
    })
    mockFetchFiltered.mockResolvedValue({
      items: [{ ...filtered[0], id: 'f-4', title: 'Older filtered' }],
      hasMore: false
    })
    render(<FeedHiddenItemsClient />)
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Load more/i }))
    })
    expect(mockFetchExpired).toHaveBeenCalledWith(1)
    expect(mockFetchFiltered).toHaveBeenCalledWith(3)
    expect(screen.getByText('Older expired')).toBeVisible()
    expect(screen.getByText('Older filtered')).toBeVisible()
    expect(screen.queryByRole('button', { name: /Load more/i })).not.toBeInTheDocument()
  })
})
