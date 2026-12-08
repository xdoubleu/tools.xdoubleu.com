import { renderHook } from '@testing-library/react'

vi.mock('swr', () => ({ __esModule: true, default: vi.fn() }))
const enqueueWrite = vi.hoisted(() => vi.fn())
vi.mock('@/lib/offline/outbox', () => ({ enqueueWrite }))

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
import { useCuratedFeed, useFetchCuratedPage, useRecordItemSignal } from '@/hooks/useCuratedFeed'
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

  it('fetches a page at an offset', async () => {
    clientMocks.listCuratedFeed.mockResolvedValueOnce({ items: [1], hasMore: true })
    const { result } = renderHook(() => useFetchCuratedPage())
    expect(await result.current(20)).toEqual({ items: [1], hasMore: true })
    expect(clientMocks.listCuratedFeed).toHaveBeenCalledWith({ limit: 20, offset: 20 })
  })

  it('queues opened and dismissed signals through the outbox', async () => {
    const { result } = renderHook(() => useRecordItemSignal())
    await result.current('a', 'opened')
    await result.current('b', 'dismissed')
    expect(enqueueWrite).toHaveBeenCalledWith(expect.anything(), {
      itemId: 'a',
      kind: ItemSignalKind.OPENED
    })
    expect(enqueueWrite).toHaveBeenCalledWith(expect.anything(), {
      itemId: 'b',
      kind: ItemSignalKind.DISMISSED
    })
  })
})
