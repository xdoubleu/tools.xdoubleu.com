import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { usePathname, useRouter } from '@/hooks/navigation'
import { useSharedList } from '@/hooks/useSharedList'

vi.mock('@/hooks/useSharedList', () => ({ useSharedList: vi.fn() }))
vi.mock('../../../apps/movies/web/components/MoviesStatsClient', () => ({ default: () => <i /> }))

import MoviesStatsPage from '../../../apps/movies/web/pages/stats/page'

function mount(page: React.ReactNode) {
  return render(<MemoryRouter>{page}</MemoryRouter>)
}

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
