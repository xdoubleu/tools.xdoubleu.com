import { fireEvent, render, screen } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { TaskSchema } from '@/lib/gen/todos/v1/todos_pb'
import { addDays } from '@/lib/todos/format'
import { localToday } from '@/lib/dates'

const actions = vi.hoisted(() => ({
  setDone: vi.fn().mockResolvedValue({}),
  updateTask: vi.fn().mockResolvedValue({})
}))
const state = vi.hoisted(() => ({ tasks: [] as unknown[] }))
vi.mock('@/hooks/useTodos', () => ({
  useTasks: () => ({ data: { tasks: state.tasks } }),
  useProjects: () => ({ data: { projects: [] } }),
  useLabels: () => ({ data: { labels: [] } }),
  useParsedQuickAdd: () => ({ data: undefined }),
  useTodoActions: () => actions
}))
vi.mock('@/components/AppSections', () => ({ default: () => <i /> }))

import TasksClient from '@/components/todos/TasksClient'

class TestPointerEvent extends MouseEvent {
  pointerType: string
  constructor(type: string, init: PointerEventInit = {}) {
    super(type, init)
    this.pointerType = init.pointerType ?? ''
  }
}

function swipe(to: number) {
  const row = screen.getByText('Pay rent').closest('li')?.querySelector<HTMLElement>('.touch-pan-y')
  if (!row) throw new Error('no swipe row')
  const init = { bubbles: true, pointerType: 'touch' }
  fireEvent(row, new TestPointerEvent('pointerdown', { ...init, clientX: 200, clientY: 0 }))
  fireEvent(row, new TestPointerEvent('pointermove', { ...init, clientX: 200 + to, clientY: 0 }))
  fireEvent(row, new TestPointerEvent('pointerup', init))
}

describe('TasksClient swipe', () => {
  beforeAll(() => vi.stubGlobal('PointerEvent', TestPointerEvent))
  afterAll(() => vi.unstubAllGlobals())
  beforeEach(() => {
    vi.clearAllMocks()
    state.tasks = [create(TaskSchema, { id: 't1', title: 'Pay rent', dueDate: '2000-01-01' })]
  })

  it('completes on a right swipe and undoes', () => {
    render(<TasksClient view="inbox" title="Inbox" />)
    swipe(120)
    expect(actions.setDone).toHaveBeenCalledWith('t1', true)
    expect(screen.getByRole('status')).toHaveTextContent('Task completed')
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(actions.setDone).toHaveBeenLastCalledWith('t1', false)
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('moves to tomorrow on a left swipe and undoes', () => {
    render(<TasksClient view="inbox" title="Inbox" />)
    swipe(-120)
    expect(actions.updateTask).toHaveBeenCalledWith(
      expect.objectContaining({ id: 't1', dueDate: addDays(localToday(), 1) })
    )
    expect(actions.updateTask.mock.calls[0][0]).not.toHaveProperty('subtasks')
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(actions.updateTask).toHaveBeenLastCalledWith(
      expect.objectContaining({ id: 't1', dueDate: '2000-01-01' })
    )
  })

  it('reopens a done task on a right swipe', () => {
    state.tasks = [create(TaskSchema, { id: 't1', title: 'Pay rent', done: true })]
    render(<TasksClient view="done" title="Done" />)
    swipe(120)
    expect(actions.setDone).toHaveBeenCalledWith('t1', false)
    expect(screen.getByRole('status')).toHaveTextContent('Task reopened')
  })
})
