import { renderHook } from '@testing-library/react'

vi.mock('swr', () => ({ __esModule: true, default: vi.fn() }))

const clientMocks = {
  listCuratedFeed: vi.fn().mockResolvedValue({ items: [] }),
  recordItemSignal: vi.fn().mockResolvedValue({})
}

vi.mock('@/lib/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/client')>()),
  createServiceClient: vi.fn(() => clientMocks)
}))
vi.mock('@/lib/feeds/prefetch', () => ({ prefetchFeedBodies: vi.fn() }))

import useSWR from 'swr'
import { useCuratedFeed, useRecordItemSignal } from '@/hooks/useCuratedFeed'
import { ItemSignalKind } from '@/lib/gen/feeds/v1/feeds_pb'
import { swrKeys } from '@/lib/swrKeys'

describe('useCuratedFeed', () => {
  it('fetches the ranked list under its key', async () => {
    renderHook(() => useCuratedFeed())
    const [key, fetcher] = vi.mocked(useSWR).mock.calls[0]
    expect(key).toBe(swrKeys.feedCurated)
    if (typeof fetcher !== 'function') throw new Error('no fetcher')
    await fetcher()
    expect(clientMocks.listCuratedFeed).toHaveBeenCalledWith({ limit: 20 })
  })

  it('records opened and dismissed signals', async () => {
    const { result } = renderHook(() => useRecordItemSignal())
    await result.current('a', 'opened')
    await result.current('b', 'dismissed')
    expect(clientMocks.recordItemSignal).toHaveBeenCalledWith({
      itemId: 'a',
      kind: ItemSignalKind.OPENED
    })
    expect(clientMocks.recordItemSignal).toHaveBeenCalledWith({
      itemId: 'b',
      kind: ItemSignalKind.DISMISSED
    })
  })
})
