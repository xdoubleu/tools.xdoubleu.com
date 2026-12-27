import { render, screen, fireEvent } from '@testing-library/react'
import { useRouter, useSearchParams } from '@/hooks/navigation'

const stub = vi.hoisted(() => (id: string) => ({ default: () => <div data-testid={id} /> }))
vi.mock('./FeedManager', () => stub('feed-manager'))
vi.mock('./FeedFilterRulesCard', () => stub('filter-rules'))
vi.mock('./FeedRuleSuggestionsCard', () => stub('rule-suggestions'))
vi.mock('./FeedDailyEmailCard', () => stub('daily-email'))
vi.mock('./UnhealthyFeeds', () => stub('unhealthy-feeds'))
vi.mock('./FeedsNotificationSettingsCard', () => stub('admin-emails'))
vi.mock('./FeedBookmarkedItemsClient', () => stub('bookmarked'))

type FeedHiddenItemsClientProps = { initialFeedId?: string }
vi.mock('./FeedHiddenItemsClient', () => ({
  default: ({ initialFeedId }: FeedHiddenItemsClientProps) => (
    <div data-testid="hidden">{initialFeedId ?? 'all'}</div>
  )
}))

import FeedsHeader from './FeedsHeader'

const replace = vi.fn()
const at = (query: string) => vi.mocked(useSearchParams).mockReturnValue(new URLSearchParams(query))

describe('FeedsHeader', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(useRouter).mockReturnValue({ push: vi.fn(), replace, back: vi.fn() })
    at('')
  })

  it('renders the page title and no More menu', () => {
    render(<FeedsHeader />)
    expect(screen.getByRole('heading', { name: 'Feeds' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'More' })).not.toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it.each([
    ['Manage feeds', 'manage'],
    ['Settings', 'settings'],
    ['Saved & hidden', 'saved']
  ])('opens the %s sheet through the URL', (name, sheet) => {
    render(<FeedsHeader />)
    fireEvent.click(screen.getByRole('button', { name }))
    expect(replace).toHaveBeenCalledWith(`/feeds?sheet=${sheet}`)
  })

  it('shows the manager for ?sheet=manage and closes back to /feeds', () => {
    at('sheet=manage')
    render(<FeedsHeader />)
    expect(screen.getByRole('dialog', { name: 'Manage feeds' })).toBeInTheDocument()
    expect(screen.getByTestId('feed-manager')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(replace).toHaveBeenCalledWith('/feeds')
  })

  it('ignores an unknown sheet', () => {
    at('sheet=nope')
    render(<FeedsHeader />)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('shows every feed setting in settings', () => {
    at('sheet=settings')
    render(<FeedsHeader />)
    expect(screen.getByRole('dialog', { name: 'Feed settings' })).toBeInTheDocument()
    for (const id of [
      'filter-rules',
      'rule-suggestions',
      'daily-email',
      'unhealthy-feeds',
      'admin-emails'
    ]) {
      expect(screen.getByTestId(id)).toBeInTheDocument()
    }
  })

  it('shows bookmarks on the saved tab and switches to hidden', () => {
    at('sheet=saved')
    render(<FeedsHeader />)
    expect(screen.getByTestId('bookmarked')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('tab', { name: 'Hidden' }))
    expect(replace).toHaveBeenCalledWith('/feeds?sheet=hidden')
  })

  it('shows the hidden tab filtered to the requested feed', () => {
    at('sheet=hidden&feed=f-1')
    render(<FeedsHeader />)
    expect(screen.getByTestId('hidden')).toHaveTextContent('f-1')
    fireEvent.click(screen.getByRole('tab', { name: 'Bookmarked' }))
    expect(replace).toHaveBeenCalledWith('/feeds?sheet=saved')
  })
})
