import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { usePathname, useRouter, useSearchParams } from '@/hooks/navigation'
import { useSharedList } from '@/hooks/useSharedList'

vi.mock('@/hooks/useSharedList', () => ({ useSharedList: vi.fn() }))
vi.mock('@/components/feeds/FeedFilteredItemsClient', () => ({
  default: ({ initialFeedId }: { initialFeedId?: string }) => (
    <div data-testid="filtered">{initialFeedId ?? 'all'}</div>
  )
}))
vi.mock('@/components/feeds/FeedExpiredItemsClient', () => ({
  default: ({ initialFeedId }: { initialFeedId?: string }) => (
    <div data-testid="expired">{initialFeedId ?? 'all'}</div>
  )
}))
vi.mock('@/components/movies/MoviesStatsClient', () => ({ default: () => <i /> }))

import FeedFilteredPage from '@/app/feeds/filtered/page'
import FeedExpiredPage from '@/app/feeds/expired/page'
import MoviesStatsPage from '@/app/movies/stats/page'

function mount(page: React.ReactNode) {
  return render(<MemoryRouter>{page}</MemoryRouter>)
}

describe('FeedFilteredPage', () => {
  it('filters to the feed named in the query', () => {
    vi.mocked(useSearchParams).mockReturnValue(new URLSearchParams('feed=f-9'))
    mount(<FeedFilteredPage />)

    expect(screen.getByTestId('filtered')).toHaveTextContent('f-9')
  })

  it('shows every feed without one', () => {
    vi.mocked(useSearchParams).mockReturnValue(new URLSearchParams())
    mount(<FeedFilteredPage />)

    expect(screen.getByTestId('filtered')).toHaveTextContent('all')
  })
})

describe('FeedExpiredPage', () => {
  it('opens on the feed named in the query string', () => {
    vi.mocked(useSearchParams).mockReturnValue(new URLSearchParams('feed=f-3'))
    mount(<FeedExpiredPage />)

    expect(screen.getByTestId('expired')).toHaveTextContent('f-3')
  })

  it('shows every feed without one', () => {
    vi.mocked(useSearchParams).mockReturnValue(new URLSearchParams())
    mount(<FeedExpiredPage />)

    expect(screen.getByTestId('expired')).toHaveTextContent('all')
  })
})

describe('MoviesStatsPage', () => {
  it('shows the movies sections with Stats current', () => {
    vi.mocked(useSharedList).mockReturnValue(false)
    vi.mocked(usePathname).mockReturnValue('/movies/stats')
    mount(<MoviesStatsPage />)

    expect(screen.getByRole('tab', { name: 'Stats' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('tab', { name: 'Backlog' })).toHaveAttribute('aria-selected', 'false')
  })

  it.each([
    [false, '/movies'],
    [true, '/movies?list=shared']
  ])('keeps the shared list (%s) when switching section', (shared, href) => {
    vi.mocked(usePathname).mockReturnValue('/movies/stats')
    vi.mocked(useSharedList).mockReturnValue(shared)
    mount(<MoviesStatsPage />)

    fireEvent.click(screen.getByRole('tab', { name: 'Backlog' }))
    expect(vi.mocked(useRouter)().push).toHaveBeenCalledWith(href)
  })
})
