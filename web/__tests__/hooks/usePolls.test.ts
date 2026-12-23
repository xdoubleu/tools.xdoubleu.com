import { renderHook } from '@testing-library/react'

const mockMutate = vi.fn<(...args: unknown[]) => Promise<undefined>>(async () => undefined)

type FnResult = { data: undefined }
const mockUseSWR = vi.fn<(...args: unknown[]) => FnResult>(() => ({ data: undefined }))
vi.mock('swr', () => ({
  __esModule: true,
  default: (...args: unknown[]) => mockUseSWR(...args),
  mutate: (...args: unknown[]) => mockMutate(...args)
}))
const c = vi.hoisted(() => ({
  listPolls: vi.fn().mockResolvedValue({}),
  getPoll: vi.fn().mockResolvedValue({}),
  setDeadline: vi.fn().mockResolvedValue({}),
  closePoll: vi.fn().mockResolvedValue({}),
  createPoll: vi.fn().mockResolvedValue({ poll: { id: 'p' } }),
  getSharedPoll: vi.fn().mockResolvedValue({}),
  castVote: vi.fn().mockResolvedValue({ vote: { id: 'v' } }),
  updateVote: vi.fn().mockResolvedValue({})
}))
vi.mock('@/lib/client', () => ({ createServiceClient: vi.fn(() => c) }))

import {
  useCreatePoll,
  usePoll,
  usePollActions,
  usePolls,
  useSharedPoll,
  useVoteActions
} from '@/hooks/usePolls'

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
      hideParticipants: false,
      closesAt: ''
    })
    expect(mockMutate).toHaveBeenCalledWith('/polls')
  })

  it('sets the deadline and closes, refreshing the poll and the list', async () => {
    const { result } = renderHook(() => usePollActions('p1'))
    await result.current.setDeadline('2030-01-01T00:00:00Z')
    expect(c.setDeadline).toHaveBeenCalledWith({ id: 'p1', closesAt: '2030-01-01T00:00:00Z' })
    expect(mockMutate).toHaveBeenCalledWith('/polls')
    expect(mockMutate).toHaveBeenCalledWith('/polls/p1')
    await result.current.close()
    expect(c.closePoll).toHaveBeenCalledWith({ id: 'p1' })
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
