import { renderHook } from '@testing-library/react'

vi.mock('swr', () => ({ __esModule: true, default: vi.fn() }))
vi.mock('@/lib/client', () => ({
  createServiceClient: vi.fn(() => ({
    getSteamGame: vi.fn().mockResolvedValue({}),
    getSteamDistribution: vi.fn().mockResolvedValue({}),
    getSteam: vi.fn().mockResolvedValue({}),
    getRecentlyActiveGames: vi.fn().mockResolvedValue({}),
    getIntegrations: vi.fn().mockResolvedValue({}),
    saveIntegrations: vi.fn().mockResolvedValue({})
  }))
}))
vi.mock('@/lib/gen/games/v1/games_pb', () => ({
  GamesService: {},
  PlayMode: { ALL: 1, SOLO: 2, CO_OP: 3 }
}))
vi.mock('@/lib/env', () => ({ getApiUrl: () => 'https://api.test' }))

import useSWR from 'swr'
import {
  useSteam,
  useSteamGame,
  useSteamDistribution,
  useSteamProgress,
  useRecentlyActiveGames,
  useWishlist,
  useSeries,
  useRefreshSteam,
  useRefreshSteamGame,
  useIntegrations,
  useSaveIntegrations,
  useSetGameCoOp
} from '@/hooks/useGames'
import { createServiceClient } from '@/lib/client'

const mockUseSWR = vi.mocked(useSWR)
const mockCreateServiceClient = vi.mocked(createServiceClient)

beforeEach(() => {
  // @ts-expect-error -- mock returns partial SWRResponse for test purposes
  mockUseSWR.mockReturnValue({ data: undefined, isLoading: false, error: undefined })
  mockUseSWR.mockClear()
  mockCreateServiceClient.mockClear()
})

describe('useSteam', () => {
  it('uses /games as key', () => {
    renderHook(() => useSteam())
    expect(mockUseSWR).toHaveBeenCalledWith('/games', expect.any(Function))
  })

  it('omits the filter for the default all mode', async () => {
    const mockClient = { getSteam: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useSteam())
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getSteam).toHaveBeenCalledWith({})
  })

  it('uses a mode-qualified key and sends the filter for a mode', async () => {
    const mockClient = { getSteam: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useSteam('co-op'))
    expect(mockUseSWR).toHaveBeenCalledWith(['/games', 'co-op'], expect.any(Function))
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getSteam).toHaveBeenCalledWith({ mode: 3 })
  })
})

describe('useRecentlyActiveGames', () => {
  it('uses /games/recent as key', () => {
    renderHook(() => useRecentlyActiveGames())
    expect(mockUseSWR).toHaveBeenCalledWith('/games/recent', expect.any(Function))
  })

  it('fetcher calls client.getRecentlyActiveGames', async () => {
    const mockClient = { getRecentlyActiveGames: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useRecentlyActiveGames())
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getRecentlyActiveGames).toHaveBeenCalledWith({})
  })
})

describe('useWishlist', () => {
  it('uses /games/wishlist as key and calls client.getWishlist', async () => {
    const mockClient = { getWishlist: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useWishlist())
    expect(mockUseSWR).toHaveBeenCalledWith('/games/wishlist', expect.any(Function))
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getWishlist).toHaveBeenCalledWith({})
  })
})

describe('useSeries', () => {
  it('uses /games/series as key and calls client.getSeries', async () => {
    const mockClient = { getSeries: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useSeries())
    expect(mockUseSWR).toHaveBeenCalledWith('/games/series', expect.any(Function))
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getSeries).toHaveBeenCalledWith({})
  })
})

describe('useSteamGame', () => {
  it('uses correct key when gameId is provided', () => {
    renderHook(() => useSteamGame(12345))
    expect(mockUseSWR).toHaveBeenCalledWith('/games/12345', expect.any(Function))
  })

  it('passes null as key when gameId is 0', () => {
    renderHook(() => useSteamGame(0))
    expect(mockUseSWR).toHaveBeenCalledWith(null, expect.any(Function))
  })

  it('fetcher calls client.getSteamGame', async () => {
    const mockClient = { getSteamGame: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useSteamGame(42))
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getSteamGame).toHaveBeenCalledWith({ gameId: 42 })
  })
})

describe('useSteamDistribution', () => {
  it('uses /games/distribution/${bucket} as key', () => {
    renderHook(() => useSteamDistribution(10))
    expect(mockUseSWR).toHaveBeenCalledWith('/games/distribution/10', expect.any(Function))
  })

  it('fetcher calls client.getSteamDistribution', async () => {
    const mockClient = { getSteamDistribution: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useSteamDistribution(10))
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getSteamDistribution).toHaveBeenCalledWith({ bucket: 10 })
  })

  it('qualifies the key and sends the filter for a mode', async () => {
    const mockClient = { getSteamDistribution: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useSteamDistribution(10, 'solo'))
    expect(mockUseSWR).toHaveBeenCalledWith(
      ['/games/distribution', 10, 'solo'],
      expect.any(Function)
    )
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getSteamDistribution).toHaveBeenCalledWith({ bucket: 10, mode: 2 })
  })
})

describe('useSteamProgress', () => {
  it('uses correct key with dates', () => {
    renderHook(() => useSteamProgress('2024-01-01', '2024-12-31'))
    const [key] = mockUseSWR.mock.calls[0]
    expect(key).toEqual(['/games/progress', '2024-01-01', '2024-12-31'])
  })

  it('uses key with undefined dates', () => {
    renderHook(() => useSteamProgress())
    const [key] = mockUseSWR.mock.calls[0]
    expect(key).toEqual(['/games/progress', undefined, undefined])
  })

  it('fetcher calls client.getSteam with dates', async () => {
    const mockClient = { getSteam: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useSteamProgress('2024-01-01', '2024-12-31'))
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getSteam).toHaveBeenCalledWith({
      dateStart: '2024-01-01',
      dateEnd: '2024-12-31'
    })
  })
})

describe('useRefreshSteam', () => {
  it('POSTs the steam refresh endpoint with credentials', async () => {
    global.fetch = vi.fn().mockResolvedValue({})
    const { result } = renderHook(() => useRefreshSteam())
    await result.current()
    expect(global.fetch).toHaveBeenCalledWith('https://api.test/games/api/progress/steam/refresh', {
      method: 'POST',
      credentials: 'include'
    })
  })
})

describe('useIntegrations', () => {
  it('uses /games/integrations as key', () => {
    renderHook(() => useIntegrations())
    expect(mockUseSWR).toHaveBeenCalledWith(
      '/games/integrations',
      expect.any(Function),
      expect.objectContaining({ revalidateOnFocus: false })
    )
  })

  it('fetcher calls client.getIntegrations', async () => {
    const mockClient = { getIntegrations: vi.fn().mockResolvedValue({}) }
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce(mockClient)
    renderHook(() => useIntegrations())
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockClient.getIntegrations).toHaveBeenCalledWith({})
  })
})

describe('useSaveIntegrations', () => {
  it('calls client.saveIntegrations with the integrations payload', async () => {
    const mockSave = vi.fn().mockResolvedValue({})
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce({ saveIntegrations: mockSave })
    const { result } = renderHook(() => useSaveIntegrations())
    const integrations = { steamUserId: '123' }
    // @ts-expect-error -- partial Integrations message is enough for the test
    await result.current(integrations)
    expect(mockSave).toHaveBeenCalledWith({ integrations })
  })
})

describe('useRefreshSteamGame', () => {
  it('calls client.refreshSteamGame with the game id', async () => {
    const mockRefresh = vi.fn().mockResolvedValue({})
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce({ refreshSteamGame: mockRefresh })
    const { result } = renderHook(() => useRefreshSteamGame())
    await result.current(1)
    expect(mockRefresh).toHaveBeenCalledWith({ gameId: 1 })
  })

  // SteamGameClient's high-poll setInterval effect depends on this function, so an
  // unstable identity restarts the timer every render and the poll never fires.
  it('keeps a stable identity across re-renders', () => {
    const { result, rerender } = renderHook(() => useRefreshSteamGame())
    const first = result.current
    rerender()
    rerender()
    expect(result.current).toBe(first)
  })
})

describe('useSetGameCoOp', () => {
  it('calls client.setGameCoOp with the game id and flag', async () => {
    const mockSet = vi.fn().mockResolvedValue({})
    // @ts-expect-error -- mock client returns partial shape
    mockCreateServiceClient.mockReturnValueOnce({ setGameCoOp: mockSet })
    const { result } = renderHook(() => useSetGameCoOp())
    await result.current(7, true)
    expect(mockSet).toHaveBeenCalledWith({ gameId: 7, coOp: true })
  })
})
