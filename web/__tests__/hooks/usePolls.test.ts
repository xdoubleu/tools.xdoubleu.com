import { renderHook } from '@testing-library/react'

const mockMutate = vi.fn<(...args: unknown[]) => Promise<undefined>>(async () => undefined)
const mockUseSWR = vi.fn<(...args: unknown[]) => { data: undefined }>(() => ({ data: undefined }))
vi.mock('swr', () => ({
  __esModule: true,
  default: (...args: unknown[]) => mockUseSWR(...args),
  mutate: (...args: unknown[]) => mockMutate(...args)
}))
const c = vi.hoisted(() => ({
  listPolls: vi.fn().mockResolvedValue({}),
  getPoll: vi.fn().mockResolvedValue({}),
  createPoll: vi.fn().mockResolvedValue({ poll: { id: 'p' } }),
  getSharedPoll: vi.fn().mockResolvedValue({}),
  castVote: vi.fn().mockResolvedValue({ vote: { id: 'v' } }),
  updateVote: vi.fn().mockResolvedValue({})
}))
vi.mock('@/lib/client', () => ({ createServiceClient: vi.fn(() => c) }))

import { useCreatePoll, usePoll, usePolls, useSharedPoll, useVoteActions } from '@/hooks/usePolls'

const fetcher = () => {
  const fn = mockUseSWR.mock.calls.at(-1)?.[1]
  if (typeof fn !== 'function') throw new Error('no fetcher')
  return Promise.resolve(fn())
}

describe('usePolls', () => {
  beforeEach(() => vi.clearAllMocks())

  it('reads through the right keys', async () => {
    renderHook(() => usePolls())
    expect(mockUseSWR.mock.calls.at(-1)?.[0]).toBe('/polls')
    await fetcher()
    expect(c.listPolls).toHaveBeenCalledWith({})
    renderHook(() => usePoll('p1'))
    await fetcher()
    expect(c.getPoll).toHaveBeenCalledWith({ id: 'p1' })
    renderHook(() => useSharedPoll('tok'))
    expect(mockUseSWR.mock.calls.at(-1)?.[0]).toEqual(['/polls/shared', 'tok'])
    await fetcher()
    expect(c.getSharedPoll).toHaveBeenCalledWith({ token: 'tok' })
  })

  it('creates a poll and refreshes the list', async () => {
    const { result } = renderHook(() => useCreatePoll())
    expect(await result.current('T', ['x'])).toEqual({ id: 'p' })
    expect(c.createPoll).toHaveBeenCalledWith({
      title: 'T',
      optionStartsAt: ['x'],
      hideParticipants: false
    })
    expect(mockMutate).toHaveBeenCalledWith('/polls')
  })

  it('casts and updates votes, refreshing the shared poll', async () => {
    const { result } = renderHook(() => useVoteActions('tok'))
    await result.current.cast('Sam', [])
    expect(c.castVote).toHaveBeenCalledWith({ token: 'tok', name: 'Sam', answers: [] })
    await result.current.update('v', 's', 'Sam', [])
    expect(c.updateVote).toHaveBeenCalledWith({
      token: 'tok',
      voteId: 'v',
      voteSecret: 's',
      name: 'Sam',
      answers: []
    })
    expect(mockMutate).toHaveBeenCalledTimes(2)
  })
})
