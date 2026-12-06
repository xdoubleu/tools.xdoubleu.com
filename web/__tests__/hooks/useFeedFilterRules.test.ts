import { renderHook } from '@testing-library/react'

const mutateMock = vi.fn()
vi.mock('swr', () => ({
  __esModule: true,
  default: vi.fn(),
  mutate: (...args: unknown[]) => mutateMock(...args)
}))

const clientMocks = {
  listFilterRules: vi.fn().mockResolvedValue({ rules: [] }),
  createFilterRule: vi.fn().mockResolvedValue({ rule: { id: 'r1', filteredCount: 0 } })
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
vi.mock('@/lib/feeds/offlineWrites', () => ({ deleteFilterRuleWrite: { id: 'deleteRule' } }))
vi.mock('@/lib/feeds/prefetch', () => ({ prefetchFeedBodies: vi.fn() }))
vi.mock('@/lib/gen/feeds/v1/feeds_pb', () => ({
  FeedService: {},
  FeedKind: { UNSPECIFIED: 0, RSS: 1, EMAIL: 2 }
}))

import useSWR from 'swr'
import { enqueueWrite, sendWrite } from '@/lib/offline/outbox'
import { deleteFilterRuleWrite } from '@/lib/feeds/offlineWrites'
import { useFilterRules, useCreateFilterRule, useDeleteFilterRule } from '@/hooks/useFeeds'
import { swrKeys } from '@/lib/swrKeys'

const mockUseSWR = vi.mocked(useSWR)

describe('filter rule hooks', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    // @ts-expect-error -- partial SWRResponse is fine for these tests
    mockUseSWR.mockReturnValue({ data: undefined })
  })

  it('useFilterRules lists rules under their own key without focus revalidation', async () => {
    renderHook(() => useFilterRules())
    const [key, fetcher, options] = mockUseSWR.mock.calls[0]!
    expect(key).toBe(swrKeys.feedFilterRules)
    expect(options).toMatchObject({ revalidateOnFocus: false })
    await fetcher!()
    expect(clientMocks.listFilterRules).toHaveBeenCalledWith({})
  })

  it('useCreateFilterRule refreshes only rules and suggestions when nothing was filtered', async () => {
    const { result } = renderHook(() => useCreateFilterRule())
    const input = { feedId: '', kind: 2, value: 'sponsored' }
    await result.current(input)
    expect(clientMocks.createFilterRule).toHaveBeenCalledWith(input)
    expect(mutateMock).toHaveBeenCalledWith(swrKeys.feedFilterRules)
    expect(mutateMock).toHaveBeenCalledWith(swrKeys.feedFilterRuleSuggestions)
    expect(mutateMock).toHaveBeenCalledTimes(2)
  })

  it('useCreateFilterRule also refreshes items and stats when items were filtered', async () => {
    clientMocks.createFilterRule.mockResolvedValueOnce({ rule: { id: 'r1', filteredCount: 3 } })
    const { result } = renderHook(() => useCreateFilterRule())
    const resp = await result.current({ feedId: 'f1', kind: 1, value: 'News' })
    expect(resp.rule?.filteredCount).toBe(3)
    expect(mutateMock).toHaveBeenCalledWith(swrKeys.feedFilterRules)
    expect(mutateMock).toHaveBeenCalledWith(swrKeys.feedStats)
    expect(mutateMock).toHaveBeenCalledWith(swrKeys.feedsSummary)
    const itemsMatcher = mutateMock.mock.calls.find(([k]) => typeof k === 'function')![0]
    expect(itemsMatcher(swrKeys.feedItems(true))).toBe(true)
    expect(itemsMatcher(swrKeys.feedFilterRules)).toBe(false)
  })

  it('useCreateFilterRule treats a response without a rule as nothing filtered', async () => {
    clientMocks.createFilterRule.mockResolvedValueOnce({})
    const { result } = renderHook(() => useCreateFilterRule())
    await result.current({ feedId: '', kind: 2, value: 'x' })
    expect(mutateMock).toHaveBeenCalledTimes(2)
  })

  it('useDeleteFilterRule sends the delete through the outbox', async () => {
    const { result } = renderHook(() => useDeleteFilterRule())
    await result.current('r1')
    expect(enqueueWrite).toHaveBeenCalledWith(deleteFilterRuleWrite, { ruleId: 'r1' })
    expect(sendWrite).toHaveBeenCalled()
  })
})

describe('email preference hooks', () => {
  it('useEmailPreferences reads the preferences', async () => {
    const { useEmailPreferences } = await import('@/hooks/useFeeds')
    renderHook(() => useEmailPreferences())
    expect(vi.mocked(useSWR).mock.calls.at(-1)?.[0]).toBe(swrKeys.feedEmailPreferences)
  })

  it('useSetDailyEmail saves then refetches the preferences', async () => {
    const setEmailPreferences = vi.fn().mockResolvedValue({})
    Object.assign(clientMocks, { setEmailPreferences })
    const { useSetDailyEmail } = await import('@/hooks/useFeeds')
    const { result } = renderHook(() => useSetDailyEmail())
    await result.current(false)
    expect(setEmailPreferences).toHaveBeenCalledWith({ dailyEmail: false })
    expect(mutateMock).toHaveBeenCalledWith(swrKeys.feedEmailPreferences)
  })
})
