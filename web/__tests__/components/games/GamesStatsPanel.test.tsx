import { render, screen, fireEvent } from '@testing-library/react'

vi.mock('@/hooks/useGames', () => ({
  useSteam: vi.fn(),
  useSteamProgress: vi.fn()
}))

vi.mock('@/components/games/SteamDistributionChart', () => {
  return {
    default: function MockSteamDistributionChart() {
      return <div data-testid="distribution-chart" />
    }
  }
})

vi.mock('@/components/games/SteamProgressChart', () => {
  return {
    default: function MockSteamProgressChart() {
      return <div data-testid="progress-chart" />
    }
  }
})

import GamesStatsPanel from '@/components/games/GamesStatsPanel'
import { useSteam, useSteamProgress } from '@/hooks/useGames'
import { create } from '@bufbuild/protobuf'
import { GetSteamResponseSchema, SteamResponseSchema } from '@/lib/gen/games/v1/games_pb'

const mockUseSteam = vi.mocked(useSteam)
const mockUseSteamProgress = vi.mocked(useSteamProgress)

function mockSteam() {
  // @ts-expect-error -- mock returns partial SWRResponse for test purposes
  mockUseSteam.mockReturnValue({
    data: create(GetSteamResponseSchema, {
      steam: create(SteamResponseSchema, {
        totalBacklog: 2,
        currentRate: '50.00',
        distribution: [1, 2, 3]
      })
    }),
    error: undefined,
    isLoading: false
  })
}

type MockProgressData = { labels: string[]; values: string[] }

function mockProgress(data: MockProgressData = { labels: [], values: [] }) {
  // @ts-expect-error -- mock returns partial SWRResponse for test purposes
  mockUseSteamProgress.mockReturnValue({
    data: create(GetSteamResponseSchema, { steam: create(SteamResponseSchema, data) }),
    isLoading: false
  })
}

describe('GamesStatsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('does not fetch or render stats until opened', () => {
    mockSteam()
    mockProgress()
    render(<GamesStatsPanel />)
    expect(mockUseSteam).not.toHaveBeenCalled()
    expect(screen.queryByTestId('distribution-chart')).not.toBeInTheDocument()
  })

  it('labels the open button and does not pin it to the window edge', () => {
    render(<GamesStatsPanel />)
    const button = screen.getByRole('button', { name: 'Open library stats' })
    expect(button).toHaveTextContent('Library stats')
    expect(button.className).not.toMatch(/fixed/)
  })

  it('renders stats and both charts when opened', () => {
    mockSteam()
    mockProgress({ labels: ['Jan'], values: ['10'] })
    render(<GamesStatsPanel />)

    fireEvent.click(screen.getByRole('button', { name: 'Open library stats' }))

    expect(screen.getByText('Total backlog')).toBeInTheDocument()
    expect(screen.getByText('50%')).toBeInTheDocument()
    expect(screen.getByTestId('distribution-chart')).toBeInTheDocument()
    expect(screen.getByTestId('progress-chart')).toBeInTheDocument()
  })

  it('refetches with the chosen play mode', () => {
    mockSteam()
    mockProgress()
    render(<GamesStatsPanel />)
    fireEvent.click(screen.getByRole('button', { name: 'Open library stats' }))
    expect(mockUseSteam).toHaveBeenLastCalledWith('all')

    // Every segment is labelled and switches the read.
    expect(screen.getByRole('tab', { name: 'All' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Solo' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Co-op' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('tab', { name: 'Solo' }))
    expect(mockUseSteam).toHaveBeenLastCalledWith('solo')

    fireEvent.click(screen.getByRole('tab', { name: 'Co-op' }))
    expect(mockUseSteam).toHaveBeenLastCalledWith('co-op')

    fireEvent.click(screen.getByRole('tab', { name: 'All' }))
    expect(mockUseSteam).toHaveBeenLastCalledWith('all')
  })

  it('shows an empty progress message when there is no data in range', () => {
    mockSteam()
    mockProgress()
    render(<GamesStatsPanel />)
    fireEvent.click(screen.getByRole('button', { name: 'Open library stats' }))
    expect(screen.getByText('No progress data for this range.')).toBeInTheDocument()
  })

  it('shows loading, error and progress-loading states', () => {
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    mockUseSteam.mockReturnValue({ data: undefined, error: undefined, isLoading: true })
    mockProgress()
    const { rerender } = render(<GamesStatsPanel />)
    fireEvent.click(screen.getByRole('button', { name: 'Open library stats' }))
    expect(screen.getByText('Loading stats…')).toBeInTheDocument()

    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    mockUseSteam.mockReturnValue({ data: undefined, error: new Error('x'), isLoading: false })
    rerender(<GamesStatsPanel />)
    expect(screen.getByText('Failed to load Steam data.')).toBeInTheDocument()

    mockSteam()
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    mockUseSteamProgress.mockReturnValue({ data: undefined, isLoading: true })
    rerender(<GamesStatsPanel />)
    expect(screen.getByText('Loading progress…')).toBeInTheDocument()
  })

  it('closes via the close chevron', () => {
    mockSteam()
    mockProgress()
    render(<GamesStatsPanel />)
    fireEvent.click(screen.getByRole('button', { name: 'Open library stats' }))
    expect(screen.getByText('Total backlog')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Close library stats' }))
    expect(screen.queryByText('Total backlog')).not.toBeInTheDocument()
  })
})
