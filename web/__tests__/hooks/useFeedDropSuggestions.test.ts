import { renderHook } from '@testing-library/react'

vi.mock('swr', () => ({ __esModule: true, default: vi.fn() }))

const clientMocks = {
  getDropSuggestions: vi.fn().mockResolvedValue({ suggestions: [] })
}

vi.mock('@/lib/client', () => ({
  createServiceClient: vi.fn(() => clientMocks)
}))
vi.mock('@/lib/offline/outbox', () => ({
  enqueueWrite: vi.fn(async () => ({ status: () => 'sent' })),
  sendWrite: vi.fn(async (pending: Promise<unknown>) => {
    await pending
    return 'sent'
  })
}))
vi.mock('@/lib/feeds/offlineWrites', () => ({ dismissDropSuggestionWrite: { id: 'dismiss' } }))
vi.mock('@/lib/feeds/prefetch', () => ({ prefetchFeedBodies: vi.fn() }))
vi.mock('@/lib/gen/feeds/v1/feeds_pb', () => ({
  FeedService: {},
  FeedKind: { UNSPECIFIED: 0, RSS: 1, EMAIL: 2 }
}))

import useSWR from 'swr'
import { enqueueWrite, sendWrite } from '@/lib/offline/outbox'
import { dismissDropSuggestionWrite } from '@/lib/feeds/offlineWrites'
import { useDismissDropSuggestion, useDropSuggestions } from '@/hooks/useFeedDropSuggestions'
import { swrKeys } from '@/lib/swrKeys'

const mockUseSWR = vi.mocked(useSWR)

describe('drop suggestion hooks', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    // @ts-expect-error -- partial SWRResponse is fine for these tests
    mockUseSWR.mockReturnValue({ data: undefined })
  })

  it('useDropSuggestions fetches under its own key without focus revalidation', async () => {
    renderHook(() => useDropSuggestions())
    const [key, fetcher, options] = mockUseSWR.mock.calls[0]!
    expect(key).toBe(swrKeys.feedDropSuggestions)
    expect(options).toMatchObject({ revalidateOnFocus: false })
    await fetcher!()
    expect(clientMocks.getDropSuggestions).toHaveBeenCalledWith({})
  })

  it('useDismissDropSuggestion sends the dismissal through the outbox', async () => {
    const { result } = renderHook(() => useDismissDropSuggestion())
    await result.current('f1')
    expect(enqueueWrite).toHaveBeenCalledWith(dismissDropSuggestionWrite, { feedId: 'f1' })
    expect(sendWrite).toHaveBeenCalled()
  })
})
