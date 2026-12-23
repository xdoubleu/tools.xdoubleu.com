import { renderHook } from '@testing-library/react'

const mockMutate = vi.fn<(...args: unknown[]) => Promise<undefined>>(async () => undefined)

type FnResult = { data: undefined }
const mockUseSWR = vi.fn<(...args: unknown[]) => FnResult>(() => ({ data: undefined }))
vi.mock('swr', () => ({
  __esModule: true,
  default: (...args: unknown[]) => mockUseSWR(...args),
  mutate: (...args: unknown[]) => mockMutate(...args)
}))
const outbox = vi.hoisted(() => ({
  enqueueWrite: vi.fn().mockResolvedValue({}),
  flushOutbox: vi.fn().mockResolvedValue(undefined)
}))
vi.mock('@/lib/offline/outbox', () => outbox)
vi.mock('@/lib/todos/offlineWrites', () => ({
  quickAddWrite: { id: 'quickAdd' },
  setTaskDoneWrite: { id: 'setDone' },
  updateTaskWrite: { id: 'update' }
}))
const c = vi.hoisted(() => {
  const ok = () => vi.fn().mockResolvedValue({})
  return {
    listTasks: ok(),
    listProjects: ok(),
    listLabels: ok(),
    parseQuickAdd: ok(),
    quickAdd: ok(),
    setTaskDone: ok(),
    updateTask: ok(),
    deleteTask: ok(),
    createSubtask: ok(),
    updateSubtask: ok(),
    deleteSubtask: ok(),
    createProject: ok(),
    updateProject: ok(),
    deleteProject: ok(),
    createLabel: ok(),
    updateLabel: ok(),
    deleteLabel: ok()
  }
})
vi.mock('@/lib/client', () => ({ createServiceClient: vi.fn(() => c) }))

import {
  mutateTodos,
  useLabels,
  useParsedQuickAdd,
  useProjects,
  useTasks,
  useTodoActions
} from '@/hooks/useTodos'

type Fetcher = () => Promise<unknown>
const fetcher = (): Fetcher => {
  const fn = mockUseSWR.mock.calls.at(-1)?.[1]
  if (typeof fn !== 'function') throw new Error('no fetcher')
  return () => Promise.resolve(fn())
}

describe('useTodos', () => {
  beforeEach(() => vi.clearAllMocks())

  it('fetches tasks by view', async () => {
    renderHook(() => useTasks({ view: 'today', today: '2026-11-29' }))
    expect(mockUseSWR.mock.calls[0][0]).toEqual(['/todos/tasks', 'today', '', '', '2026-11-29'])
    await fetcher()()
    expect(c.listTasks).toHaveBeenCalledWith({
      view: 2,
      projectId: '',
      labelId: '',
      today: '2026-11-29'
    })
  })

  it('fetches projects and labels', async () => {
    renderHook(() => useProjects())
    await fetcher()()
    renderHook(() => useLabels())
    await fetcher()()
    expect(c.listProjects).toHaveBeenCalled()
    expect(c.listLabels).toHaveBeenCalled()
  })

  it('skips the parse for blank text', async () => {
    renderHook(() => useParsedQuickAdd('  ', 't'))
    expect(mockUseSWR.mock.calls[0][0]).toBeNull()
    renderHook(() => useParsedQuickAdd(' hi ', 't'))
    expect(mockUseSWR.mock.calls[1][0]).toEqual(['/todos/parse', 'hi', 't'])
    await fetcher()()
    expect(c.parseQuickAdd).toHaveBeenCalledWith({ text: 'hi', today: 't' })
  })

  it('sweeps only task lists', async () => {
    await mutateTodos()
    const match = mockMutate.mock.calls[0][0]
    if (typeof match !== 'function') throw new Error('no matcher')
    expect(match(['/todos/tasks', 'inbox'])).toBe(true)
    expect(match('/todos/projects')).toBe(false)
  })

  it('writes and refreshes', async () => {
    const { result } = renderHook(() => useTodoActions())
    const a = result.current
    await a.quickAdd('x', 't')
    await a.setDone('1', true)
    await a.updateTask({ id: '1' })
    await a.deleteTask('1')
    await a.createSubtask('1', 's')
    await a.updateSubtask('2', 's', true)
    await a.deleteSubtask('2')
    await a.createProject('p', '')
    await a.updateProject('1', 'p', '')
    await a.deleteProject('1')
    await a.createLabel('l', '')
    await a.updateLabel('1', 'l', '')
    await a.deleteLabel('1')
    // The task writes go through the outbox instead of the client.
    expect(outbox.enqueueWrite).toHaveBeenCalledTimes(3)
    expect(outbox.flushOutbox).toHaveBeenCalledTimes(3)
    for (const fn of Object.values(c)) {
      if (
        fn !== c.quickAdd &&
        fn !== c.setTaskDone &&
        fn !== c.updateTask &&
        fn !== c.listTasks &&
        fn !== c.listProjects &&
        fn !== c.listLabels &&
        fn !== c.parseQuickAdd
      )
        expect(fn).toHaveBeenCalled()
    }
    expect(mockMutate).toHaveBeenCalledWith('/todos/projects')
    expect(mockMutate).toHaveBeenCalledWith('/todos/labels')
  })
})
