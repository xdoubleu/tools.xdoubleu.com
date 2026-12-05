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

  it.each([
    ['picks', 'recommendations'],
    ['profile', 'profile'],
    ['stats', 'stats'],
    ['shows', 'shows'],
    ['history', 'events']
  ] as const)('shows only the %s section', (section, testId) => {
    render(<TasteClient section={section} />)
    const all = ['recommendations', 'profile', 'stats', 'shows', 'events']
    for (const id of all) {
      if (id === testId) expect(screen.getByTestId(id)).toBeInTheDocument()
      else expect(screen.queryByTestId(id)).not.toBeInTheDocument()
    }
  })

  it('labels the history log', () => {
    render(<TasteClient section="history" />)
    expect(screen.getByText('Log')).toBeInTheDocument()
  })

  it('switches to the family taste and says what it covers', () => {
    mockListParam = 'list=shared'
    render(<TasteClient section="picks" />)
    expect(screen.getByRole('tab', { name: 'Family' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByText(/read as one person/)).toBeInTheDocument()
  })

  it('has no shows in the family scope', () => {
    mockListParam = 'list=shared'
    render(<TasteClient section="shows" />)
    expect(screen.queryByTestId('shows')).not.toBeInTheDocument()
    expect(screen.getByText(/switch to Mine/)).toBeInTheDocument()
  })
})
