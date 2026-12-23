import { fireEvent, render, screen } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { TaskSchema, SubtaskSchema } from '@/lib/gen/todos/v1/todos_pb'

const actions = vi.hoisted(() => ({
  quickAdd: vi.fn().mockResolvedValue({}),
  setDone: vi.fn().mockResolvedValue({}),
  updateTask: vi.fn().mockResolvedValue({}),
  deleteTask: vi.fn().mockResolvedValue({}),
  createSubtask: vi.fn().mockResolvedValue({}),
  updateSubtask: vi.fn().mockResolvedValue({}),
  deleteSubtask: vi.fn().mockResolvedValue({})
}))

type UndefinedShape = { data?: unknown; error?: unknown }
const state = vi.hoisted(() => ({
  tasks: { data: undefined, error: undefined } as UndefinedShape,
  parsed: undefined as unknown
}))
vi.mock('@/hooks/useTodos', () => ({
  useTasks: () => state.tasks,
  useProjects: () => ({ data: { projects: [{ id: 'p1', name: 'Home', color: '' }] } }),
  useLabels: () => ({ data: { labels: [{ id: 'l1', name: 'bills', color: '' }] } }),
  useParsedQuickAdd: () => ({ data: state.parsed }),
  useTodoActions: () => actions
}))
vi.mock('@/components/AppSections', () => ({ default: () => <i /> }))

import TasksClient from '@/components/todos/TasksClient'

const task = create(TaskSchema, {
  id: 't1',
  title: 'Pay rent',
  description: 'notes',
  projectId: 'p1',
  dueDate: '2000-01-01',
  priority: 4,
  labelIds: ['l1'],
  subtasks: [create(SubtaskSchema, { id: 's1', title: 'Call', done: false })]
})

describe('TasksClient', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    state.tasks = { data: { tasks: [task] } }
    state.parsed = undefined
  })

  it('shows loading, error and empty states', () => {
    state.tasks = {}
    const { rerender } = render(<TasksClient view="inbox" title="Inbox" />)
    expect(screen.queryByText('Nothing here.')).toBeNull()
    state.tasks = { error: new Error('x') }
    rerender(<TasksClient view="inbox" title="Inbox" />)
    expect(screen.getByText('Failed to load tasks.')).toBeInTheDocument()
    state.tasks = { data: { tasks: [] } }
    rerender(<TasksClient view="inbox" title="Inbox" />)
    expect(screen.getByText('Nothing here.')).toBeInTheDocument()
  })

  it('lets the list span the content area instead of a narrow column', () => {
    render(<TasksClient view="inbox" title="Inbox" />)
    const list = screen.getByRole('list', { name: 'Inbox' })
    const frame = list.closest('div.w-full')
    expect(frame?.className).not.toMatch(/max-w-xl/)
    expect(list.className).not.toMatch(/(^|\s)(h-|max-h-|overflow-y)/)
  })

  it('renders a task row and toggles it', () => {
    render(<TasksClient view="inbox" title="Inbox" />)
    expect(screen.getByText('Pay rent')).toBeInTheDocument()
    expect(screen.getByText(/Home · @bills · 0\/1/)).toBeInTheDocument()
    expect(screen.getByText('Overdue')).toBeInTheDocument()
    fireEvent.click(screen.getByLabelText('Complete Pay rent'))
    expect(actions.setDone).toHaveBeenCalledWith('t1', true)
  })

  it('edits, adds subtasks and deletes from the detail sheet', async () => {
    render(<TasksClient view="inbox" title="Inbox" />)
    fireEvent.click(screen.getByText('Pay rent'))
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Pay rent now' } })
    fireEvent.change(screen.getByLabelText('Priority'), { target: { value: '2' } })
    fireEvent.click(screen.getByRole('button', { name: 'bills' }))
    fireEvent.change(screen.getByLabelText('New subtask'), { target: { value: 'Email' } })
    fireEvent.keyDown(screen.getByLabelText('New subtask'), { key: 'Enter' })
    expect(actions.createSubtask).toHaveBeenCalledWith('t1', 'Email')
    fireEvent.click(screen.getByLabelText('Complete Call'))
    expect(actions.updateSubtask).toHaveBeenCalledWith('s1', 'Call', true)
    fireEvent.click(screen.getByLabelText('Remove Call'))
    expect(actions.deleteSubtask).toHaveBeenCalledWith('s1')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await screen.findByText('Inbox')
    expect(actions.updateTask).toHaveBeenCalledWith(
      expect.objectContaining({ id: 't1', title: 'Pay rent now', priority: 2, labelIds: [] })
    )
  })

  it('deletes after confirming', async () => {
    render(<TasksClient view="inbox" title="Inbox" />)
    fireEvent.click(screen.getByText('Pay rent'))
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }))
    const buttons = await screen.findAllByRole('button', { name: 'Delete' })
    fireEvent.click(buttons[buttons.length - 1])
    await vi.waitFor(() => expect(actions.deleteTask).toHaveBeenCalledWith('t1'))
  })

  it('shows an error when saving fails', async () => {
    actions.updateTask.mockRejectedValueOnce(new Error('no'))
    render(<TasksClient view="inbox" title="Inbox" />)
    fireEvent.click(screen.getByText('Pay rent'))
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByText('Could not save the task.')).toBeInTheDocument()
  })

  it('quick adds with a live preview', async () => {
    state.parsed = {
      title: 'Pay rent',
      project: 'home',
      labels: ['bills'],
      priority: 4,
      dueDate: '2026-11-30',
      deadline: '2026-12-01',
      recur: 'every week'
    }
    render(<TasksClient view="inbox" title="Inbox" />)
    fireEvent.click(screen.getByLabelText('Quick add task'))
    fireEvent.change(screen.getByLabelText('Task'), {
      target: { value: 'Pay rent #home @bills p1' }
    })
    expect(screen.getAllByText('#home')).toHaveLength(2)
    expect(screen.getByText('Repeats every week')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Add task' }))
    await vi.waitFor(() =>
      expect(actions.quickAdd).toHaveBeenCalledWith('Pay rent #home @bills p1', expect.any(String))
    )
  })

  it('reports a quick add failure', async () => {
    actions.quickAdd.mockRejectedValueOnce(new Error('no'))
    render(<TasksClient view="inbox" title="Inbox" />)
    fireEvent.click(screen.getByLabelText('Quick add task'))
    fireEvent.change(screen.getByLabelText('Task'), { target: { value: 'x' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add task' }))
    expect(await screen.findByText('Could not add the task.')).toBeInTheDocument()
  })
})

describe('TaskDetailSheet fields', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    state.tasks = { data: { tasks: [task] } }
  })

  it('saves every edited field and adds a subtask with the button', async () => {
    render(<TasksClient view="inbox" title="Inbox" />)
    fireEvent.click(screen.getByText('Pay rent'))
    const sub = screen.getByLabelText('New subtask')
    fireEvent.keyDown(sub, { key: 'a' })
    fireEvent.keyDown(sub, { key: 'Enter' })
    expect(actions.createSubtask).not.toHaveBeenCalled()
    fireEvent.change(sub, { target: { value: 'Pack' } })
    fireEvent.click(screen.getAllByRole('button', { name: 'Add' })[0])
    await vi.waitFor(() => expect(actions.createSubtask).toHaveBeenCalledWith('t1', 'Pack'))

    fireEvent.change(screen.getByLabelText('Notes'), { target: { value: 'n' } })
    fireEvent.change(screen.getByLabelText('Project'), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText('Due'), { target: { value: '2030-01-02' } })
    fireEvent.change(screen.getByLabelText('Deadline'), { target: { value: '2030-01-03' } })
    fireEvent.change(screen.getByLabelText('Repeats'), { target: { value: 'every day' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await vi.waitFor(() =>
      expect(actions.updateTask).toHaveBeenCalledWith(
        expect.objectContaining({
          description: 'n',
          projectId: '',
          dueDate: '2030-01-02',
          deadline: '2030-01-03',
          recur: 'every day'
        })
      )
    )
  })

  it('does not save a blank title and reports a failed delete', async () => {
    actions.deleteTask.mockRejectedValueOnce(new Error('no'))
    render(<TasksClient view="inbox" title="Inbox" />)
    fireEvent.click(screen.getByText('Pay rent'))
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: ' ' } })
    fireEvent.submit(screen.getByLabelText('Title'))
    expect(actions.updateTask).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }))
    const buttons = await screen.findAllByRole('button', { name: 'Delete' })
    fireEvent.click(buttons[buttons.length - 1])
    expect(await screen.findByText('Could not delete the task.')).toBeInTheDocument()
  })
})

describe('TaskDetailSheet closing', () => {
  it('closes with Escape and when the task has no labels to pick', () => {
    state.tasks = { data: { tasks: [task] } }
    render(<TasksClient view="inbox" title="Inbox" />)
    fireEvent.click(screen.getByText('Pay rent'))
    expect(screen.getByLabelText('Title')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByLabelText('Title'), { key: 'Escape' })
    expect(screen.queryByLabelText('Title')).toBeNull()
  })

  describe('keyboard shortcuts', () => {
    const press = (k: string, target: Element = document.body) =>
      fireEvent.keyDown(target, { key: k })

    it('selects with j/k, completes with e and clears with Escape', () => {
      render(<TasksClient view="inbox" title="Inbox" />)
      press('j')
      expect(screen.getByText('Pay rent').closest('li')).toHaveAttribute('aria-current', 'true')
      press('e')
      expect(actions.setDone).toHaveBeenCalledWith('t1', true)
      press('Escape')
      expect(screen.getByText('Pay rent').closest('li')).not.toHaveAttribute('aria-current')
      press('k')
      expect(screen.getByText('Pay rent').closest('li')).toHaveAttribute('aria-current', 'true')
    })

    it('opens the selected task with Enter', () => {
      render(<TasksClient view="inbox" title="Inbox" />)
      press('Enter')
      expect(screen.queryByLabelText('Title')).toBeNull()
      press('ArrowDown')
      press('Enter')
      expect(screen.getByLabelText('Title')).toBeInTheDocument()
    })

    it('opens quick add with q and ignores keys typed into it', () => {
      render(<TasksClient view="inbox" title="Inbox" />)
      press('q')
      const input = screen.getByRole('textbox')
      press('j', input)
      press('q', input)
      expect(screen.getAllByRole('textbox')).toHaveLength(1)
      expect(screen.getByText('Pay rent').closest('li')).not.toHaveAttribute('aria-current')
    })

    it('lists the shortcuts with ?', () => {
      render(<TasksClient view="inbox" title="Inbox" />)
      press('?')
      expect(screen.getByText('Keyboard shortcuts')).toBeInTheDocument()
    })
  })
})
