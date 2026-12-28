import { renderHook } from '@testing-library/react'

vi.mock('swr', () => ({ __esModule: true, default: vi.fn() }))
const listFeedItems = vi.fn().mockResolvedValue({ items: [] })
vi.mock('@/lib/client', () => ({ createServiceClient: vi.fn(() => ({ listFeedItems })) }))

import useSWR from 'swr'
import { swrKeys } from '@/lib/swrKeys'
import { useFeedItems } from './useFeeds'

const mockUseSWR = vi.mocked(useSWR)

describe('useFeedItems', () => {
  it('fetches the newest items under the feed items key, not again on focus', async () => {
    renderHook(() => useFeedItems())
    const [key, fetcher, options] = mockUseSWR.mock.calls[0]!
    expect(key).toBe(swrKeys.feedItems)
    await fetcher!()
    expect(listFeedItems).toHaveBeenCalledWith({ limit: 50 })
    expect(options).toEqual({ revalidateOnFocus: false })
  })
})
