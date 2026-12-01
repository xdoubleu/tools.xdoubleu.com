let mockListParam = ''
const mockReplace = vi.fn()
vi.mock('@/hooks/navigation', () => ({
  useRouter: () => ({ push: vi.fn(), replace: mockReplace }),
  usePathname: () => '/movies',
  useSearchParams: () => new URLSearchParams(mockListParam)
}))

import { render, screen } from '@testing-library/react'

vi.mock('@/components/taste/TasteProfile', () => ({
  __esModule: true,
  default: () => <div data-testid="profile" />
}))
vi.mock('@/components/taste/TasteRecommendations', () => ({
  __esModule: true,
  default: () => <div data-testid="recommendations" />
}))
vi.mock('@/components/taste/TasteStats', () => ({
  __esModule: true,
  default: () => <div data-testid="stats" />
}))
vi.mock('@/components/taste/TasteShows', () => ({
  __esModule: true,
  default: () => <div data-testid="shows" />
}))
vi.mock('@/components/taste/TasteEvents', () => ({
  __esModule: true,
  default: () => <div data-testid="events" />
}))

import TasteClient from '@/components/taste/TasteClient'

describe('TasteClient', () => {
  beforeEach(() => {
    mockListParam = ''
  })

  it('shows the profile and stats above the log', () => {
    render(<TasteClient />)
    expect(screen.getByTestId('profile')).toBeInTheDocument()
    expect(screen.getByTestId('recommendations')).toBeInTheDocument()
    expect(screen.getByTestId('stats')).toBeInTheDocument()
    expect(screen.getByTestId('shows')).toBeInTheDocument()
    expect(screen.getByText('Log')).toBeInTheDocument()
    expect(screen.getByTestId('events')).toBeInTheDocument()
  })

  it('puts the shows that steer the picks beside them, above the stats', () => {
    render(<TasteClient />)
    const row = screen.getByTestId('recommendations').parentElement?.parentElement
    expect(row).toBe(screen.getByTestId('shows').parentElement?.parentElement)
    expect(row).toHaveClass('lg:flex-row')
    expect(row?.nextElementSibling).toBe(screen.getByTestId('stats'))
  })

  it('switches to the family taste and says what it covers', () => {
    mockListParam = 'list=shared'
    render(<TasteClient />)
    expect(screen.getByRole('tab', { name: 'Family' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByText(/read as one person/)).toBeInTheDocument()
    // Shows are personal: the shared list covers movies and series only.
    expect(screen.queryByTestId('shows')).not.toBeInTheDocument()
  })
})
