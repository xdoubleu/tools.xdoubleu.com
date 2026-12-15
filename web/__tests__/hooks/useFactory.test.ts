import { renderHook } from '@testing-library/react'

const sampleKeys = [
  '/factory/tasks',
  '/factory/repos',
  '/factory/runners',
  ['/factory/task', 't-1'],
  '/taste/shows',
  undefined
]
let revalidated: unknown[] = []
const mockMutate = vi.fn(async (match: string | ((key: unknown) => boolean)) => {
  revalidated = typeof match === 'function' ? sampleKeys.filter(match) : [match]
})
vi.mock('swr', () => ({
  __esModule: true,
  default: vi.fn(),
  useSWRConfig: () => ({ mutate: mockMutate })
}))
const mockClient = {
  listTasks: vi.fn().mockResolvedValue({ tasks: [] }),
  getTask: vi.fn().mockResolvedValue({ comments: [] }),
  createTask: vi.fn().mockResolvedValue({ task: { id: 'new' } }),
  updateTask: vi.fn().mockResolvedValue({}),
  listJobEvents: vi.fn(),
  moveTask: vi.fn().mockResolvedValue({}),
  addComment: vi.fn().mockResolvedValue({}),
  runTask: vi.fn().mockResolvedValue({}),
  stopJob: vi.fn().mockResolvedValue({}),
  listRoutines: vi.fn().mockResolvedValue({ routines: [] }),
  saveRoutine: vi.fn().mockResolvedValue({}),
  runRoutine: vi.fn().mockResolvedValue({}),
  stopRoutine: vi.fn().mockResolvedValue({}),
  deleteRoutine: vi.fn().mockResolvedValue({}),
  setPickupPaused: vi.fn().mockResolvedValue({}),
  listRepos: vi.fn().mockResolvedValue({ repos: [] }),
  createRepo: vi.fn().mockResolvedValue({}),
  updateRepo: vi.fn().mockResolvedValue({}),
  archiveRepo: vi.fn().mockResolvedValue({}),
  regenerateAlertSecret: vi.fn().mockResolvedValue({ secret: 'wk_secret' }),
  listAgentAccounts: vi.fn().mockResolvedValue({ accounts: [] }),
  getMonitoring: vi.fn().mockResolvedValue({ count: 0, sections: [] }),
  listRunners: vi.fn().mockResolvedValue({ runners: [] }),
  createRunner: vi.fn().mockResolvedValue({ pairingCode: 'ABCDE-FGHJK' }),
  revokeRunner: vi.fn().mockResolvedValue({}),
  listChats: vi.fn().mockResolvedValue({ chats: [] }),
  startChat: vi.fn().mockResolvedValue({ chat: { id: 'c1' } }),
  attachChatRepo: vi.fn().mockResolvedValue({ chat: { id: 'c1', repoId: 'r1' } }),
  sendChatMessage: vi.fn().mockResolvedValue({}),
  answerChat: vi.fn().mockResolvedValue({}),
  switchChat: vi.fn().mockResolvedValue({}),
  stopChat: vi.fn().mockResolvedValue({ chat: { id: 'c1', report: 'left' } }),
  handOffChat: vi.fn().mockResolvedValue({ chat: { id: 'c1' }, task: { id: 't1' } })
}
vi.mock('@/lib/client', () => ({
  createServiceClient: vi.fn(() => mockClient)
}))
vi.mock('@/lib/gen/factory/v1/factory_pb', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  TaskService: {},
  RepoService: {},
  ChatService: {}
}))
vi.mock('@/lib/gen/factory/v1/agent_accounts_pb', () => ({ AgentAccountService: {} }))
vi.mock('@/lib/gen/factory/v1/monitoring_pb', () => ({ MonitoringService: {} }))
vi.mock('@/lib/gen/factory/v1/runners_pb', () => ({ RunnerAdminService: {} }))

import useSWR from 'swr'
import {
  useChatActions,
  useFactoryChats,
  useFactoryActions,
  useFactoryAgents,
  useFactoryRepos,
  useFactoryRoutines,
  useFactoryMonitoring,
  useFactoryRunners,
  useRunnerRelease,
  RUNNER_POLL_MS,
  useFactoryTask,
  useFactoryTasks,
  useJobLog
} from '@/hooks/useFactory'
import { create } from '@bufbuild/protobuf'
import {
  GetTaskResponseSchema,
  JobEventSchema,
  JobSchema,
  JobStatus,
  ListRoutinesResponseSchema
} from '@/lib/gen/factory/v1/factory_pb'
import { JOB_POLL_MS } from '@/lib/factory/board'
import { LOG_POLL_MS } from '@/lib/factory/joblog'

const mockUseSWR = vi.mocked(useSWR)
const fields = { title: 't', body: 'b', priority: 3, labels: ['x'] }
const repoFields = {
  owner: 'o',
  name: 'n',
  defaultBranch: 'main',
  autoPickup: false,
  requireReview: false,
  timeLimitMinutes: 30,
  sentryProjects: ['check-in'],
  redPrLabel: 'deps',
  redPrBranchPrefix: 'agent/'
}

beforeEach(() => {
  vi.clearAllMocks()
  revalidated = []
  // Runs the fetcher for a non-null key, like SWR would.
  // @ts-expect-error -- mock returns partial SWRResponse for test purposes
  mockUseSWR.mockImplementation((key: unknown, fetcher: unknown) => {
    if (key !== null && typeof fetcher === 'function') void fetcher()
    return { data: undefined, isLoading: false, error: undefined }
  })
})

describe('useFactoryTasks', () => {
  it('fetches the board', () => {
    renderHook(() => useFactoryTasks())
    expect(mockUseSWR).toHaveBeenCalledWith('/factory/tasks', expect.any(Function))
    expect(mockClient.listTasks).toHaveBeenCalledWith({})
  })
})

describe('useFactoryRepos', () => {
  it('fetches the repos', () => {
    renderHook(() => useFactoryRepos())
    expect(mockUseSWR).toHaveBeenCalledWith('/factory/repos', expect.any(Function))
    expect(mockClient.listRepos).toHaveBeenCalledWith({})
  })
})

describe('useFactoryAgents', () => {
  it('fetches the agent accounts under the shared agents key', () => {
    renderHook(() => useFactoryAgents())
    expect(mockUseSWR).toHaveBeenCalledWith('/user-management/agents', expect.any(Function))
    expect(mockClient.listAgentAccounts).toHaveBeenCalledWith({})
  })
})

describe('useFactoryRoutines', () => {
  it('fetches the routines and polls only while a job is on the way', () => {
    renderHook(() => useFactoryRoutines())
    expect(mockUseSWR).toHaveBeenCalledWith('/factory/routines', expect.any(Function), {
      refreshInterval: expect.any(Function)
    })
    expect(mockClient.listRoutines).toHaveBeenCalledWith({})

    const refresh = mockUseSWR.mock.calls[0][2]?.refreshInterval
    if (typeof refresh !== 'function') throw new Error('refreshInterval is not a function')
    const withJob = (status: JobStatus) =>
      create(ListRoutinesResponseSchema, {
        routines: [{ name: 'r', lastJob: create(JobSchema, { status }) }, { name: 'none' }]
      })
    expect(refresh(withJob(JobStatus.RUNNING))).toBe(JOB_POLL_MS)
    expect(refresh(withJob(JobStatus.SUCCEEDED))).toBe(0)
    expect(refresh(undefined)).toBe(0)
  })
})

describe('useFactoryRunners', () => {
  it('fetches the runners and refreshes them on a timer', () => {
    renderHook(() => useFactoryRunners())
    expect(mockUseSWR).toHaveBeenCalledWith('/factory/runners', expect.any(Function), {
      refreshInterval: RUNNER_POLL_MS
    })
    expect(mockClient.listRunners).toHaveBeenCalledWith({})
    // Under the 45 s window the server counts a runner online for.
    expect(RUNNER_POLL_MS).toBe(15_000)
  })
})

describe('useFactoryMonitoring', () => {
  it('fetches the monitoring report', () => {
    renderHook(() => useFactoryMonitoring())
    expect(mockUseSWR).toHaveBeenCalledWith('/factory/monitoring', expect.any(Function))
    expect(mockClient.getMonitoring).toHaveBeenCalledWith({})
  })
})

describe('useRunnerRelease', () => {
  const load = async () => {
    renderHook(() => useRunnerRelease())
    expect(mockUseSWR).toHaveBeenCalledWith(
      '/downloads/factory-runner-release.txt',
      expect.any(Function)
    )
    const fetcher = mockUseSWR.mock.calls.at(-1)?.[1]
    if (typeof fetcher !== 'function') throw new Error('no fetcher')
    return String(await fetcher(''))
  }

  afterEach(() => vi.unstubAllGlobals())

  it('reads the served release without caching it', async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, text: async () => 'abc123\n' })
    vi.stubGlobal('fetch', fetchMock)
    expect(await load()).toBe('abc123')
    expect(fetchMock).toHaveBeenCalledWith('/downloads/factory-runner-release.txt', {
      cache: 'no-store'
    })
  })

  it('is empty when no release is published', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, text: async () => '<html>' }))
    expect(await load()).toBe('')
  })
})

describe('useFactoryTask', () => {
  it('fetches one task', () => {
    renderHook(() => useFactoryTask('t-1'))
    expect(mockUseSWR).toHaveBeenCalledWith(
      ['/factory/task', 't-1'],
      expect.any(Function),
      expect.objectContaining({ refreshInterval: expect.any(Function) })
    )
    expect(mockClient.getTask).toHaveBeenCalledWith({ id: 't-1' })
  })

  it('refreshes only while the newest job is queued or running', () => {
    renderHook(() => useFactoryTask('t-1'))
    const options = mockUseSWR.mock.calls.at(-1)?.[2]
    const interval = typeof options === 'object' ? options.refreshInterval : undefined
    if (typeof interval !== 'function') throw new Error('no refresh interval')
    const withJob = (status: number) =>
      create(GetTaskResponseSchema, { jobs: [create(JobSchema, { status })] })
    expect(interval(withJob(1))).toBe(JOB_POLL_MS)
    expect(interval(withJob(2))).toBe(JOB_POLL_MS)
    expect(interval(withJob(3))).toBe(0)
    expect(interval(create(GetTaskResponseSchema, {}))).toBe(0)
    expect(interval(undefined)).toBe(0)
  })

  it('does not fetch without an id', () => {
    renderHook(() => useFactoryTask(null))
    expect(mockUseSWR).toHaveBeenCalledWith(null, expect.any(Function), expect.anything())
    expect(mockClient.getTask).not.toHaveBeenCalled()
  })
})

describe('useFactoryActions', () => {
  it('creates, returns the task and revalidates only factory keys', async () => {
    const { result } = renderHook(() => useFactoryActions())
    const task = await result.current.create({ ...fields, repoId: 'r-1' })
    expect(mockClient.createTask).toHaveBeenCalledWith({ ...fields, repoId: 'r-1' })
    expect(task).toEqual({ id: 'new' })
    expect(revalidated).toEqual([
      '/factory/tasks',
      '/factory/repos',
      '/factory/runners',
      ['/factory/task', 't-1']
    ])
  })

  it('updates, moves and comments, each revalidating', async () => {
    const { result } = renderHook(() => useFactoryActions())

    await result.current.update('t-1', fields)
    expect(mockClient.updateTask).toHaveBeenCalledWith({ id: 't-1', ...fields })

    await result.current.move('t-1', 2)
    expect(mockClient.moveTask).toHaveBeenCalledWith({ id: 't-1', status: 2 })

    await result.current.comment('t-1', 'hi')
    expect(mockClient.addComment).toHaveBeenCalledWith({ taskId: 't-1', body: 'hi' })

    expect(mockMutate).toHaveBeenCalledTimes(3)
  })

  it('regenerates a repo alert secret, returning it once', async () => {
    const { result } = renderHook(() => useFactoryActions())

    const secret = await result.current.regenerateAlertSecret('r-1')
    expect(mockClient.regenerateAlertSecret).toHaveBeenCalledWith({ id: 'r-1' })
    expect(secret).toBe('wk_secret')
  })

  it('runs a task and revalidates', async () => {
    const { result } = renderHook(() => useFactoryActions())
    await result.current.run('t-1')
    expect(mockClient.runTask).toHaveBeenCalledWith({ taskId: 't-1' })
    expect(mockMutate).toHaveBeenCalledTimes(1)
  })

  it('revalidates when a run is refused, since the server still moves the task', async () => {
    mockClient.runTask.mockRejectedValueOnce(new Error('Not run'))
    const { result } = renderHook(() => useFactoryActions())
    await expect(result.current.run('t-1')).rejects.toThrow('Not run')
    expect(mockMutate).toHaveBeenCalledTimes(1)
  })

  it('pauses and resumes auto pickup, revalidating each time', async () => {
    const { result } = renderHook(() => useFactoryActions())
    await result.current.setPickupPaused(true)
    expect(mockClient.setPickupPaused).toHaveBeenCalledWith({ paused: true })
    await result.current.setPickupPaused(false)
    expect(mockClient.setPickupPaused).toHaveBeenLastCalledWith({ paused: false })
    expect(mockMutate).toHaveBeenCalledTimes(2)
  })

  it('stops the job and revalidates', async () => {
    const { result } = renderHook(() => useFactoryActions())
    await result.current.stop('t-1')
    expect(mockClient.stopJob).toHaveBeenCalledWith({ taskId: 't-1' })
    expect(mockMutate).toHaveBeenCalledTimes(1)
  })

  it('saves, runs and stops a routine, revalidating each time', async () => {
    const { result } = renderHook(() => useFactoryActions())
    const fields = { name: 'noop', repoId: 'r1', enabled: true, intervalMinutes: 60 }
    await result.current.saveRoutine(fields)
    expect(mockClient.saveRoutine).toHaveBeenCalledWith(fields)
    await result.current.runRoutine('noop')
    expect(mockClient.runRoutine).toHaveBeenCalledWith({ name: 'noop' })
    await result.current.stopRoutine('noop')
    expect(mockClient.stopRoutine).toHaveBeenCalledWith({ name: 'noop' })
    await result.current.deleteRoutine('noop')
    expect(mockClient.deleteRoutine).toHaveBeenCalledWith({ name: 'noop' })
    expect(mockMutate).toHaveBeenCalledTimes(4)
  })

  it('revalidates a refused routine run too', async () => {
    mockClient.runRoutine.mockRejectedValueOnce(new Error('refused'))
    const { result } = renderHook(() => useFactoryActions())
    await expect(result.current.runRoutine('noop')).rejects.toThrow('refused')
    expect(mockMutate).toHaveBeenCalledTimes(1)
  })

  it('adds, edits and archives repos, each revalidating', async () => {
    const { result } = renderHook(() => useFactoryActions())

    await result.current.createRepo(repoFields)
    expect(mockClient.createRepo).toHaveBeenCalledWith({ repo: repoFields })

    await result.current.updateRepo('r-1', repoFields)
    expect(mockClient.updateRepo).toHaveBeenCalledWith({ repo: { id: 'r-1', ...repoFields } })

    await result.current.archiveRepo('r-1')
    expect(mockClient.archiveRepo).toHaveBeenCalledWith({ id: 'r-1' })

    expect(mockMutate).toHaveBeenCalledTimes(3)
  })

  it('creates a runner, returning its one-time pairing code, and revokes one', async () => {
    const { result } = renderHook(() => useFactoryActions())

    const created = await result.current.createRunner('Home Mac', '123456')
    expect(mockClient.createRunner).toHaveBeenCalledWith({ name: 'Home Mac', totpCode: '123456' })
    expect(created).toEqual({ pairingCode: 'ABCDE-FGHJK' })

    await result.current.revokeRunner('r-1')
    expect(mockClient.revokeRunner).toHaveBeenCalledWith({ id: 'r-1' })

    expect(mockMutate).toHaveBeenCalledTimes(2)
  })
})

describe('useJobLog', () => {
  const event = (seq: number) => create(JobEventSchema, { seq, kind: 'assistant', payload: '{}' })
  const mockSwrMutate = vi.fn()

  // The fetcher the hook gave SWR on its latest render.
  const fetcher = async (): Promise<unknown> => {
    const call = mockUseSWR.mock.calls.at(-1)
    if (!call || typeof call[1] !== 'function') throw new Error('no fetcher')
    return await call[1](call[0])
  }

  beforeEach(() => {
    mockClient.listJobEvents.mockReset()
    mockSwrMutate.mockReset()
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    mockUseSWR.mockImplementation(() => ({ data: undefined, mutate: mockSwrMutate }))
  })

  it('fetches nothing without a job', () => {
    renderHook(() => useJobLog(null, false))
    expect(mockUseSWR).toHaveBeenCalledWith(null, expect.any(Function), expect.anything())
    expect(mockClient.listJobEvents).not.toHaveBeenCalled()
  })

  it('reads only what is new after the last event seen, and keeps what it had', async () => {
    mockClient.listJobEvents
      .mockResolvedValueOnce({ events: [event(1), event(2)] })
      .mockResolvedValueOnce({ events: [event(3)] })
    renderHook(() => useJobLog('j-1', true))

    expect(await fetcher()).toHaveLength(2)
    expect(mockClient.listJobEvents).toHaveBeenLastCalledWith({ jobId: 'j-1', afterSeq: 0 })
    const all = await fetcher()
    expect(mockClient.listJobEvents).toHaveBeenLastCalledWith({ jobId: 'j-1', afterSeq: 2 })
    expect(all).toHaveLength(3)
  })

  it('keeps reading while the server answers with a full page', async () => {
    const page = Array.from({ length: 500 }, (_, i) => event(i + 1))
    mockClient.listJobEvents
      .mockResolvedValueOnce({ events: page })
      .mockResolvedValueOnce({ events: [event(501)] })
    renderHook(() => useJobLog('j-1', true))

    expect(await fetcher()).toHaveLength(501)
    expect(mockClient.listJobEvents).toHaveBeenNthCalledWith(2, { jobId: 'j-1', afterSeq: 500 })
  })

  it('does not let a slower overlapping read roll back a newer one', async () => {
    let releaseSlow: (value: unknown) => void = () => {}
    mockClient.listJobEvents
      .mockImplementationOnce(() => new Promise((resolve) => (releaseSlow = resolve)))
      .mockResolvedValueOnce({ events: [event(1), event(2)] })
    renderHook(() => useJobLog('j-1', true))

    const slow = fetcher()
    const fast = await fetcher()
    expect(fast).toHaveLength(2)
    releaseSlow({ events: [event(1)] })
    expect(await slow).toHaveLength(2)

    // And what is kept is the newer read: the next poll starts after seq 2.
    mockClient.listJobEvents.mockResolvedValueOnce({ events: [] })
    await fetcher()
    expect(mockClient.listJobEvents).toHaveBeenLastCalledWith({ jobId: 'j-1', afterSeq: 2 })
  })

  it('keeps each jobs log apart and resumes one it comes back to', async () => {
    mockClient.listJobEvents.mockResolvedValue({ events: [event(1), event(2), event(3)] })
    const { rerender } = renderHook(({ id }) => useJobLog(id, false), {
      initialProps: { id: 'j-1' }
    })
    await fetcher()
    rerender({ id: 'j-2' })
    mockClient.listJobEvents.mockResolvedValue({ events: [event(1)] })
    expect(await fetcher()).toHaveLength(1)

    // Back to j-1: it resumes after its own last event.
    rerender({ id: 'j-1' })
    mockClient.listJobEvents.mockResolvedValue({ events: [event(4)] })
    expect(await fetcher()).toHaveLength(4)
    expect(mockClient.listJobEvents).toHaveBeenLastCalledWith({ jobId: 'j-1', afterSeq: 3 })
  })

  it('starts over for another job', async () => {
    mockClient.listJobEvents.mockResolvedValue({ events: [event(1)] })
    const { rerender } = renderHook(({ id }) => useJobLog(id, false), {
      initialProps: { id: 'j-1' }
    })
    await fetcher()
    rerender({ id: 'j-2' })
    await fetcher()
    expect(mockClient.listJobEvents).toHaveBeenLastCalledWith({ jobId: 'j-2', afterSeq: 0 })
  })

  it('polls while the job is active and refreshes once more when it stops', () => {
    const { rerender } = renderHook(({ active }) => useJobLog('j-1', active), {
      initialProps: { active: true }
    })
    const options = () => mockUseSWR.mock.calls.at(-1)?.[2]
    expect(options()).toEqual({ refreshInterval: LOG_POLL_MS })
    expect(mockSwrMutate).not.toHaveBeenCalled()

    rerender({ active: false })
    expect(options()).toEqual({ refreshInterval: 0 })
    expect(mockSwrMutate).toHaveBeenCalledTimes(1)

    rerender({ active: false })
    expect(mockSwrMutate).toHaveBeenCalledTimes(1)
  })

  it('does not refresh a log that was never active', () => {
    renderHook(() => useJobLog('j-1', false))
    expect(mockSwrMutate).not.toHaveBeenCalled()
  })
})

describe('chats', () => {
  it('lists every chat', () => {
    renderHook(() => useFactoryChats())
    expect(mockUseSWR).toHaveBeenCalledWith('/factory/chats', expect.any(Function))
    expect(mockClient.listChats).toHaveBeenCalledWith({ activeOnly: false })
  })

  it('starts, sends, answers and closes', async () => {
    mockMutate.mockClear()
    const { result } = renderHook(() => useChatActions())
    expect(await result.current.start('r1', 2, 'run1')).toEqual({ id: 'c1' })
    expect(mockClient.startChat).toHaveBeenCalledWith({
      repoId: 'r1',
      harness: 2,
      runnerId: 'run1',
      taskId: ''
    })
    await result.current.start('r1', 2, 'run1', 't1')
    expect(mockClient.startChat).toHaveBeenLastCalledWith({
      repoId: 'r1',
      harness: 2,
      runnerId: 'run1',
      taskId: 't1'
    })
    await result.current.send('c1', 'hi')
    expect(mockClient.sendChatMessage).toHaveBeenCalledWith({ id: 'c1', text: 'hi' })
    await result.current.answer('c1', 'yes')
    expect(mockClient.answerChat).toHaveBeenCalledWith({ id: 'c1', text: 'yes', askId: 0 })
    await result.current.switchTo('c1', 1)
    expect(mockClient.switchChat).toHaveBeenCalledWith({ id: 'c1', harness: 1, model: '' })
    expect(await result.current.close('c1')).toEqual({ id: 'c1', report: 'left' })
    expect(mockClient.stopChat).toHaveBeenCalledWith({ id: 'c1', report: '', summary: '' })
    await result.current.close('c1', 'Done.')
    expect(mockClient.stopChat).toHaveBeenLastCalledWith({
      id: 'c1',
      report: '',
      summary: 'Done.'
    })
    expect(mockMutate).toHaveBeenCalledTimes(4)
  })

  it('attaches a repo to a repo-less chat and refreshes the chats', async () => {
    mockMutate.mockClear()
    const { result } = renderHook(() => useChatActions())
    expect(await result.current.attachRepo('c1', 'r1')).toEqual({ id: 'c1', repoId: 'r1' })
    expect(mockClient.attachChatRepo).toHaveBeenCalledWith({ id: 'c1', repoId: 'r1' })
    expect(mockMutate).toHaveBeenCalledWith('/factory/chats')
  })

  it('hands a chat off and refreshes the chats and the board', async () => {
    mockMutate.mockClear()
    const { result } = renderHook(() => useChatActions())
    const res = await result.current.handOff('c1', 'Finish', 'note')
    expect(res.task).toEqual({ id: 't1' })
    expect(mockClient.handOffChat).toHaveBeenCalledWith({
      id: 'c1',
      title: 'Finish',
      report: 'note'
    })
    expect(mockMutate).toHaveBeenCalledWith('/factory/chats')
    expect(mockMutate).toHaveBeenCalledWith('/factory/tasks')
  })
})
