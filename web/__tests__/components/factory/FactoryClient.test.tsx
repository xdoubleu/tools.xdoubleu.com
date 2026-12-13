import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { Code, ConnectError } from '@connectrpc/connect'

let mockQuery = ''
const mockReplace = vi.fn()
const mockPush = vi.fn()
vi.mock('@/hooks/navigation', () => ({
  useSearchParams: () => new URLSearchParams(mockQuery),
  usePathname: () => '/factory',
  useRouter: () => ({ replace: mockReplace, push: mockPush })
}))
const mockSetPaused = vi.fn()
const mockMove = vi.fn()
vi.mock('@/hooks/useFactory', () => ({
  useFactoryActions: () => ({ setPickupPaused: mockSetPaused, move: mockMove }),
  useFactoryTasks: vi.fn(),
  useFactoryRepos: vi.fn(),
  useFactoryRunners: vi.fn()
}))
vi.mock('@/components/factory/TaskCard', () => ({
  __esModule: true,
  default: ({
    task,
    repo,
    awaitingApproval,
    dragging,
    onOpen,
    onWait,
    onDragStart,
    onDragEnd
  }: {
    task: { id: string; title: string }
    repo?: { name: string }
    awaitingApproval?: boolean
    dragging?: boolean
    onOpen: (id: string) => void
    onWait: (task: { id: string }) => void
    onDragStart: (event: unknown, task: { id: string }) => void
    onDragEnd: () => void
  }) => (
    <button
      data-task-id={task.id}
      data-dragging={dragging}
      onClick={() => onOpen(task.id)}
      onDragStart={(e) => onDragStart(e, task)}
      onDragEnd={() => onDragEnd()}
    >
      {task.title}
      {repo && <span data-testid="repo">{repo.name}</span>}
      {awaitingApproval && <span data-testid="awaiting">awaiting</span>}
      <span
        role="button"
        aria-label="wait"
        onClick={(e) => {
          e.stopPropagation()
          onWait(task)
        }}
      />
    </button>
  )
}))
vi.mock('@/components/factory/WaitDialog', () => ({
  __esModule: true,
  default: ({
    task,
    onSubmit,
    onClose
  }: {
    task: { id: string }
    onSubmit: (wait: { text: string }) => Promise<void>
    onClose: () => void
  }) => (
    <div data-testid="wait-dialog">
      {task.id}
      <button onClick={() => void onSubmit({ text: 'why' }).then(onClose)}>submit wait</button>
    </div>
  )
}))
vi.mock('@/components/factory/TaskDetail', () => ({
  __esModule: true,
  default: ({ id, onClose }: { id: string; onClose: () => void }) => (
    <div data-testid="detail" onClick={onClose}>
      {id}
    </div>
  )
}))
vi.mock('@/components/factory/TaskDialog', () => ({
  __esModule: true,
  default: ({
    defaultRepoId,
    onSaved,
    onClose
  }: {
    defaultRepoId?: string
    onSaved: (id: string) => void
    onClose: () => void
  }) => (
    <div data-testid="create" data-default-repo={defaultRepoId}>
      <button onClick={() => onSaved('new-id')}>save</button>
      <button onClick={onClose}>close</button>
    </div>
  )
}))

vi.mock('@/components/factory/LocalGitHubApp', () => ({
  __esModule: true,
  default: ({ onClose }: { onClose: () => void }) => (
    <div data-testid="local-settings">
      <button onClick={onClose}>close settings</button>
    </div>
  )
}))

import FactoryClient from '@/components/factory/FactoryClient'
import { useFactoryRepos, useFactoryRunners, useFactoryTasks } from '@/hooks/useFactory'
import { ListRunnersResponseSchema, RunnerSchema } from '@/lib/gen/factory/v1/runners_pb'
import {
  ListReposResponseSchema,
  ListTasksResponseSchema,
  RepoSchema,
  TaskSchema,
  TaskStatus,
  WaitKind
} from '@/lib/gen/factory/v1/factory_pb'

function mockTasks(value: { data?: unknown; error?: Error; isLoading?: boolean }) {
  // @ts-expect-error -- partial SWRResponse
  vi.mocked(useFactoryTasks).mockReturnValue({ isLoading: false, ...value })
}

const board = create(ListTasksResponseSchema, {
  tasks: [
    create(TaskSchema, { id: 'a', title: 'Alpha', status: TaskStatus.BACKLOG, repoId: 'r1' }),
    create(TaskSchema, { id: 'b', title: 'Beta', status: TaskStatus.DONE, repoId: 'r2' })
  ]
})

const oneRepo = create(ListReposResponseSchema, {
  repos: [create(RepoSchema, { id: 'r1', owner: 'octo', name: 'cat' })]
})
const twoRepos = create(ListReposResponseSchema, {
  repos: [
    create(RepoSchema, { id: 'r1', owner: 'octo', name: 'cat' }),
    create(RepoSchema, { id: 'r2', owner: 'octo', name: 'dog' })
  ]
})

function mockRunners(data?: unknown) {
  // @ts-expect-error -- partial SWRResponse
  vi.mocked(useFactoryRunners).mockReturnValue({ data })
}

function mockRepos(data?: unknown) {
  // @ts-expect-error -- partial SWRResponse
  vi.mocked(useFactoryRepos).mockReturnValue({ data })
}

beforeEach(() => {
  vi.clearAllMocks()
  mockQuery = ''
  mockSetPaused.mockResolvedValue(undefined)
  mockMove.mockResolvedValue(undefined)
  mockRepos(undefined)
  mockRunners(undefined)
})

describe('FactoryClient', () => {
  it('offers Settings only in the local app, which has no sibling sections', () => {
    mockTasks({ data: board })
    const { unmount } = render(<FactoryClient />)
    expect(screen.queryByRole('button', { name: 'Settings' })).not.toBeInTheDocument()
    unmount()

    render(<FactoryClient showSections={false} />)
    fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    expect(screen.getByTestId('local-settings')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'close settings' }))
    expect(screen.queryByTestId('local-settings')).not.toBeInTheDocument()
  })

  it('shows every column with its tasks and counts', () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    for (const name of ['Backlog', 'Ready', 'In progress', 'In review', 'Needs you']) {
      expect(screen.getByRole('region', { name })).toBeInTheDocument()
    }
    expect(screen.getByRole('region', { name: 'Backlog' })).toHaveTextContent('Alpha')
    expect(screen.getAllByText('Nothing here.')).toHaveLength(5)
  })

  it('has no Waiting column', () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    expect(screen.queryByRole('region', { name: 'Waiting' })).not.toBeInTheDocument()
  })

  it('collapses empty sections by default and toggles a section on tap', () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    const backlog = within(screen.getByRole('region', { name: 'Backlog' })).getByRole('button', {
      name: /Backlog/
    })
    expect(backlog).toHaveAttribute('aria-expanded', 'true')
    const empty = within(screen.getByRole('region', { name: 'Needs you' })).getByRole('button', {
      name: /Needs you/
    })
    expect(empty).toHaveAttribute('aria-expanded', 'false')
    const body = (button: HTMLElement) => button.closest('section')!.lastElementChild!
    const chevron = (button: HTMLElement) => button.querySelector('[aria-hidden]')!
    expect(body(backlog)).not.toHaveClass('hidden')
    expect(body(backlog)).toHaveClass('md:block', 'md:overflow-y-auto', 'space-y-2')
    expect(chevron(backlog)).toHaveClass('md:hidden', 'rotate-90')
    expect(body(empty)).toHaveClass('hidden')
    expect(chevron(empty)).toHaveClass('md:hidden')
    expect(chevron(empty)).not.toHaveClass('rotate-90')
    expect(screen.getByRole('region', { name: 'Backlog' })).toHaveClass('flex', 'md:min-h-0')
    fireEvent.click(backlog)
    expect(backlog).toHaveAttribute('aria-expanded', 'false')
    expect(body(backlog)).toHaveClass('hidden')
    fireEvent.click(empty)
    expect(empty).toHaveAttribute('aria-expanded', 'true')
    expect(body(empty)).not.toHaveClass('hidden')
  })

  it('keeps Done tasks off the board until the Done toggle is on', () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    expect(screen.queryByRole('region', { name: 'Done' })).not.toBeInTheDocument()
    expect(screen.queryByText('Beta')).not.toBeInTheDocument()
    const toggle = screen.getByRole('button', { name: 'Show done tasks' })
    expect(toggle).toHaveTextContent('Done 1')
    fireEvent.click(toggle)
    expect(screen.getByRole('region', { name: 'Done' })).toHaveTextContent('Beta')
  })

  it('shows when the Claude limit lifts, only while it is still in force', () => {
    const inTwoHours = new Date(Date.now() + 2 * 3600_000).toISOString()
    mockTasks({
      data: create(ListTasksResponseSchema, { tasks: [], claudeLimitedUntil: inTwoHours })
    })
    const { rerender } = render(<FactoryClient />)
    expect(screen.getByText(/^Limited until /)).toBeInTheDocument()

    const gone = new Date(Date.now() - 3600_000).toISOString()
    mockTasks({ data: create(ListTasksResponseSchema, { tasks: [], claudeLimitedUntil: gone }) })
    rerender(<FactoryClient />)
    expect(screen.queryByText(/Limited until/)).not.toBeInTheDocument()

    mockTasks({ data: board })
    rerender(<FactoryClient />)
    expect(screen.queryByText(/Limited until/)).not.toBeInTheDocument()
  })

  it('shows a banner while queued work waits with nothing running', () => {
    mockTasks({ data: create(ListTasksResponseSchema, { tasks: [], queueStalled: true }) })
    const { rerender } = render(<FactoryClient />)
    expect(screen.getByText(/nothing is running/)).toBeInTheDocument()

    mockTasks({ data: create(ListTasksResponseSchema, { tasks: [], queueStalled: false }) })
    rerender(<FactoryClient />)
    expect(screen.queryByText(/nothing is running/)).not.toBeInTheDocument()
  })

  it('shows how many lingering pull requests hold auto pickup', () => {
    mockTasks({ data: create(ListTasksResponseSchema, { tasks: [], lingeringPullRequests: 2 }) })
    const { rerender } = render(<FactoryClient />)
    expect(screen.getByText('Paused: 2 lingering PRs')).toBeInTheDocument()

    mockTasks({ data: create(ListTasksResponseSchema, { tasks: [], lingeringPullRequests: 1 }) })
    rerender(<FactoryClient />)
    expect(screen.getByText('Paused: 1 lingering PR')).toBeInTheDocument()

    mockTasks({ data: create(ListTasksResponseSchema, { tasks: [], lingeringPullRequests: 0 }) })
    rerender(<FactoryClient />)
    expect(screen.queryByText(/lingering/)).not.toBeInTheDocument()
  })

  it('takes the notice down by itself once the limit has lifted', () => {
    vi.useFakeTimers()
    try {
      const inOneMinute = new Date(Date.now() + 60_000).toISOString()
      mockTasks({
        data: create(ListTasksResponseSchema, { tasks: [], claudeLimitedUntil: inOneMinute })
      })
      render(<FactoryClient />)
      expect(screen.getByText(/^Limited until /)).toBeInTheDocument()

      act(() => {
        vi.advanceTimersByTime(90_000)
      })
      expect(screen.queryByText(/Limited until/)).not.toBeInTheDocument()
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows loading and error states', () => {
    mockTasks({ isLoading: true })
    const { unmount } = render(<FactoryClient />)
    expect(screen.getByText(/Loading board/)).toBeInTheDocument()
    unmount()

    mockTasks({ error: new Error('boom') })
    render(<FactoryClient />)
    expect(screen.getByText(/Failed to load the board/)).toBeInTheDocument()
  })

  it('opens a task and closes it again', () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Alpha' }))
    expect(screen.getByTestId('detail')).toHaveTextContent('a')
    fireEvent.click(screen.getByTestId('detail'))
    expect(screen.queryByTestId('detail')).not.toBeInTheDocument()
  })

  it('opens the task a link names, and nothing without one', () => {
    mockTasks({ data: board })
    const plain = render(<FactoryClient />)
    expect(screen.queryByTestId('detail')).not.toBeInTheDocument()
    plain.unmount()

    mockQuery = '?task=a'
    render(<FactoryClient />)
    expect(screen.getByTestId('detail')).toHaveTextContent('a')
    fireEvent.click(screen.getByTestId('detail'))
    expect(screen.queryByTestId('detail')).not.toBeInTheDocument()
  })

  it('creates a task and opens it', () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('button', { name: 'New task' }))
    fireEvent.click(screen.getByRole('button', { name: 'save' }))
    expect(screen.getByTestId('detail')).toHaveTextContent('new-id')
    fireEvent.click(screen.getByRole('button', { name: 'close' }))
    expect(screen.queryByTestId('create')).not.toBeInTheDocument()
  })

  it('shows no columns until the board arrives, and no error or spinner beside data', () => {
    mockTasks({ isLoading: true })
    const { unmount } = render(<FactoryClient />)
    expect(screen.queryAllByRole('region')).toHaveLength(0)
    unmount()

    mockTasks({ data: board, error: new Error('refetch failed'), isLoading: true })
    render(<FactoryClient />)
    expect(screen.queryByText(/Failed to load/)).not.toBeInTheDocument()
    expect(screen.queryByText(/Loading board/)).not.toBeInTheDocument()
    expect(screen.getAllByRole('region')).toHaveLength(6)
  })

  it('starts without the create sheet or an open task', () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    expect(screen.queryByTestId('create')).not.toBeInTheDocument()
    expect(screen.queryByTestId('detail')).not.toBeInTheDocument()
  })

  it('does not show an error while the board has not failed', () => {
    mockTasks({ isLoading: true })
    render(<FactoryClient />)
    expect(screen.queryByText(/Failed to load/)).not.toBeInTheDocument()
  })

  it('shows whether the runner is online, and links to its page', () => {
    mockTasks({ data: board })
    const { unmount } = render(<FactoryClient />)
    expect(screen.getByRole('tab', { name: 'Board' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByText('No runner')).toBeInTheDocument()
    expect(screen.getByText('No runner').className).toContain('text-subtle')
    fireEvent.click(screen.getByRole('tab', { name: 'Runner' }))
    expect(mockPush).toHaveBeenCalledWith('/factory/runners')
    unmount()

    mockRunners(
      create(ListRunnersResponseSchema, {
        runners: [create(RunnerSchema, { id: 'r1', pairedAt: 'x', online: true, lastSeen: 'x' })]
      })
    )
    render(<FactoryClient />)
    expect(screen.getByText('Online')).toBeInTheDocument()
    expect(screen.getByText('Online').className).toContain('text-success')
  })

  it('shows why jobs are off for an online runner', () => {
    mockTasks({ data: board })
    mockRunners(
      create(ListRunnersResponseSchema, {
        runners: [
          create(RunnerSchema, {
            id: 'r1',
            pairedAt: 'x',
            online: true,
            lastSeen: 'x',
            jobsOff: 'no sandbox'
          })
        ]
      })
    )
    render(<FactoryClient />)
    expect(screen.getByTestId('runner-jobs-off')).toHaveTextContent('no sandbox')
  })

  it('no longer links to the agent accounts', () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    expect(screen.queryByRole('link', { name: 'Agents' })).not.toBeInTheDocument()
  })

  it('opens the repo settings from the section tabs', () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('tab', { name: 'Repos' }))
    expect(mockPush).toHaveBeenCalledWith('/factory/repos')
  })

  it('filters the board to one product', () => {
    mockTasks({
      data: create(ListTasksResponseSchema, {
        tasks: [
          create(TaskSchema, {
            id: 'b1',
            title: 'Book task',
            status: TaskStatus.BACKLOG,
            repoId: 'r1',
            labels: ['books']
          }),
          create(TaskSchema, {
            id: 'p1',
            title: 'Platform task',
            status: TaskStatus.BACKLOG,
            repoId: 'r1',
            labels: ['platform']
          })
        ]
      })
    })
    render(<FactoryClient />)
    expect(screen.getByRole('button', { name: 'Book task' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Platform task' })).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Product'), { target: { value: 'books' } })
    expect(screen.getByRole('button', { name: 'Book task' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Platform task' })).not.toBeInTheDocument()
    expect(mockReplace).toHaveBeenLastCalledWith('/factory?label=books')
  })

  describe('label and epic filters', () => {
    const labelled = (id: string, labels: string[]) =>
      create(TaskSchema, { id, title: id, status: TaskStatus.BACKLOG, labels })
    const board = () =>
      mockTasks({
        data: create(ListTasksResponseSchema, {
          tasks: [
            labelled('a', ['books', 'epic:reader', 'urgent']),
            labelled('b', ['books', 'epic:shelf']),
            labelled('c', ['feeds', 'epic:reader', 'urgent'])
          ]
        })
      })
    const shown = () =>
      ['a', 'b', 'c'].filter((id) => screen.queryByRole('button', { name: id }) !== null)

    it('counts tasks per option and lists only the picked product\u2019s epics', () => {
      board()
      render(<FactoryClient />)
      const options = (name: string) =>
        within(screen.getByLabelText(name))
          .getAllByRole('option')
          .map((o) => o.textContent)
      expect(options('Product')).toContain('books (2)')
      expect(options('Product')).toContain('feeds (1)')
      expect(options('Product')).toContain('trains (0)')
      expect(options('Epic')).toEqual(['All epics', 'reader (2)', 'shelf (1)'])

      fireEvent.change(screen.getByLabelText('Product'), { target: { value: 'feeds' } })
      expect(options('Epic')).toEqual(['All epics', 'reader (1)'])
      expect(options('Product')).toContain('books (2)')
    })

    it('combines product, epic and extra labels with AND, one chip per extra label', () => {
      board()
      render(<FactoryClient />)
      expect(screen.getByRole('option', { name: 'reader (2)' })).toBeInTheDocument()

      fireEvent.change(screen.getByLabelText('Epic'), { target: { value: 'epic:reader' } })
      expect(shown()).toEqual(['a', 'c'])
      fireEvent.change(screen.getByLabelText('Product'), { target: { value: 'books' } })
      expect(shown()).toEqual(['a'])

      fireEvent.change(screen.getByLabelText('Add label filter'), { target: { value: 'urgent' } })
      expect(shown()).toEqual(['a'])
      expect(mockReplace).toHaveBeenLastCalledWith(
        '/factory?label=epic%3Areader&label=books&label=urgent'
      )

      fireEvent.click(screen.getByRole('button', { name: 'Remove label filter urgent' }))
      expect(shown()).toEqual(['a'])
      fireEvent.change(screen.getByLabelText('Epic'), { target: { value: '' } })
      expect(shown()).toEqual(['a', 'b'])
      expect(mockReplace).toHaveBeenLastCalledWith('/factory?label=books')
    })

    it('filters by type', () => {
      board()
      render(<FactoryClient />)
      expect(
        within(screen.getByLabelText('Type'))
          .getAllByRole('option')
          .map((o) => o.textContent)
      ).toEqual(['All types', 'feature (0)', 'bug (0)', 'chore (0)', 'documentation (0)'])
      // Product, epic and type labels have their own selects, so only free-form ones are addable.
      expect(
        within(screen.getByLabelText('Add label filter'))
          .getAllByRole('option')
          .map((o) => o.textContent)
      ).toEqual(['Add label…', 'urgent'])
      fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'bug' } })
      expect(mockReplace).toHaveBeenLastCalledWith('/factory?label=bug')
    })

    it('restores the filter from the URL and keeps an open task link', () => {
      board()
      mockQuery = '?task=a&label=epic:reader&label=urgent'
      render(<FactoryClient />)
      expect(shown()).toEqual(['a', 'c'])
      expect(screen.getByLabelText('Epic')).toHaveValue('epic:reader')
      expect(screen.getByRole('button', { name: 'Remove label filter urgent' })).toBeInTheDocument()

      fireEvent.change(screen.getByLabelText('Product'), { target: { value: 'feeds' } })
      expect(shown()).toEqual(['c'])
      expect(mockReplace).toHaveBeenLastCalledWith(
        '/factory?task=a&label=epic%3Areader&label=urgent&label=feeds'
      )
    })

    it('clears the query when nothing is filtered any more', () => {
      board()
      mockQuery = '?label=books'
      render(<FactoryClient />)
      fireEvent.change(screen.getByLabelText('Product'), { target: { value: '' } })
      expect(mockReplace).toHaveBeenLastCalledWith('/factory')
    })
  })

  describe('auto pickup', () => {
    const pickupRepos = create(ListReposResponseSchema, {
      repos: [create(RepoSchema, { id: 'r1', owner: 'octo', name: 'cat', autoPickup: true })]
    })

    it('shows nothing about it while no repo has it on', () => {
      mockTasks({ data: board })
      mockRepos(oneRepo)
      render(<FactoryClient />)
      expect(screen.queryByText('Auto pickup')).not.toBeInTheDocument()
      expect(screen.queryByRole('button', { name: 'Pause' })).not.toBeInTheDocument()
    })

    it('shows it once any one of several repos has it on, and not while loading', () => {
      const mixed = create(ListReposResponseSchema, {
        repos: [
          create(RepoSchema, { id: 'r1', owner: 'octo', name: 'cat', autoPickup: false }),
          create(RepoSchema, { id: 'r2', owner: 'octo', name: 'dog', autoPickup: true })
        ]
      })
      mockRepos(mixed)
      mockTasks({ isLoading: true })
      const { unmount } = render(<FactoryClient />)
      expect(screen.queryByText(/Auto pickup/)).not.toBeInTheDocument()
      unmount()

      mockTasks({ data: board })
      render(<FactoryClient />)
      expect(screen.getByText(/Auto pickup/)).toHaveTextContent('Auto pickup On')
    })

    it('pauses it from the board, and resumes it', async () => {
      mockTasks({ data: board })
      mockRepos(pickupRepos)
      const { unmount } = render(<FactoryClient />)
      expect(screen.getByText('On').className).toContain('text-success')
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
      fireEvent.click(screen.getByRole('button', { name: 'Pause' }))
      await waitFor(() => expect(mockSetPaused).toHaveBeenCalledWith(true))
      unmount()

      mockTasks({ data: create(ListTasksResponseSchema, { tasks: [], pickupPaused: true }) })
      render(<FactoryClient />)
      expect(screen.getByText('Paused').className).toContain('text-warn')
      fireEvent.click(screen.getByRole('button', { name: 'Resume' }))
      await waitFor(() => expect(mockSetPaused).toHaveBeenLastCalledWith(false))
    })

    it('says why it could not be changed', async () => {
      mockSetPaused.mockRejectedValueOnce(new Error('only a human can resume'))
      mockTasks({ data: board })
      mockRepos(pickupRepos)
      render(<FactoryClient />)
      fireEvent.click(screen.getByRole('button', { name: 'Pause' }))
      expect(await screen.findByRole('alert')).toHaveTextContent('only a human can resume')

      mockSetPaused.mockRejectedValueOnce('boom')
      fireEvent.click(screen.getByRole('button', { name: 'Pause' }))
      await waitFor(() =>
        expect(screen.getByRole('alert')).toHaveTextContent('Couldn\u2019t change auto pickup')
      )

      fireEvent.click(screen.getByRole('button', { name: 'Pause' }))
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
    })

    it('flags a Ready task of such a repo whose text is not approved', () => {
      const ready = (id: string, pickupApproved: boolean) =>
        create(TaskSchema, {
          id,
          title: id,
          status: TaskStatus.READY,
          repoId: 'r1',
          pickupApproved
        })
      mockTasks({
        data: create(ListTasksResponseSchema, { tasks: [ready('A', false), ready('B', true)] })
      })
      mockRepos(pickupRepos)
      render(<FactoryClient />)
      expect(screen.getAllByTestId('awaiting')).toHaveLength(1)
      expect(screen.getByRole('button', { name: /A/ })).toHaveTextContent('awaiting')
    })
  })

  it('keeps the selects behind a Filters button on phones and counts the active ones', () => {
    mockTasks({ data: board })
    mockRepos(twoRepos)
    render(<FactoryClient />)
    const toggle = screen.getByRole('button', { name: 'Filters' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    fireEvent.change(screen.getByLabelText('Repo'), { target: { value: 'r2' } })
    expect(screen.getByRole('button', { name: 'Filters (1)' })).toBeInTheDocument()
  })

  it('offers no repo filter or repo names with a single repo', () => {
    mockTasks({ data: board })
    mockRepos(oneRepo)
    render(<FactoryClient />)
    expect(screen.queryByLabelText('Repo')).not.toBeInTheDocument()
    expect(screen.queryByTestId('repo')).not.toBeInTheDocument()
  })

  it('filters the board by repo and names each task repo when there are several', () => {
    mockTasks({ data: board })
    mockRepos(twoRepos)
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Show done tasks' }))
    expect(screen.getAllByTestId('repo').map((e) => e.textContent)).toEqual(['cat', 'dog'])
    expect(screen.getByRole('option', { name: 'All repos' })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: 'octo/dog' })).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Repo'), { target: { value: 'r2' } })
    expect(screen.queryByRole('button', { name: /Alpha/ })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Beta/ })).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Repo'), { target: { value: '' } })
    expect(screen.getByRole('button', { name: /Alpha/ })).toBeInTheDocument()
  })

  it('starts a new task in the repo being filtered to', () => {
    mockTasks({ data: board })
    mockRepos(twoRepos)
    render(<FactoryClient />)
    fireEvent.change(screen.getByLabelText('Repo'), { target: { value: 'r2' } })
    fireEvent.click(screen.getByRole('button', { name: 'New task' }))
    expect(screen.getByTestId('create')).toHaveAttribute('data-default-repo', 'r2')
  })

  it('offers a label filter once a task has a label, and shows only matching tasks', () => {
    const labelled = (labels: string[]) =>
      create(TaskSchema, {
        id: labels[0] ?? 'x',
        title: labels.join('+') || 'Plain',
        status: TaskStatus.BACKLOG,
        labels
      })
    mockTasks({
      data: create(ListTasksResponseSchema, {
        tasks: [labelled(['bug']), labelled(['ui']), labelled([])]
      })
    })
    render(<FactoryClient />)

    expect(screen.getByRole('option', { name: 'Add label…' })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Add label filter'), { target: { value: 'ui' } })
    expect(screen.getByRole('button', { name: 'ui' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'bug' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Plain' })).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Remove label filter ui' }))
    expect(screen.getByRole('button', { name: 'bug' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Plain' })).toBeInTheDocument()
  })

  it('moves a card dropped on another column', async () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Show done tasks' }))
    const dt = { getData: vi.fn(() => 'a'), setData: vi.fn() }
    fireEvent.drop(screen.getByRole('region', { name: 'Done' }), {
      dataTransfer: dt
    })
    await waitFor(() => expect(mockMove).toHaveBeenCalledWith('a', TaskStatus.DONE))
  })

  it('asks for a reason when a card is given a wait, and keeps its column', async () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    fireEvent.click(screen.getAllByRole('button', { name: 'wait' })[0])
    expect(mockMove).not.toHaveBeenCalled()
    expect(screen.getByTestId('wait-dialog')).toHaveTextContent('a')
    fireEvent.click(screen.getByRole('button', { name: 'submit wait' }))
    await waitFor(() =>
      expect(mockMove).toHaveBeenCalledWith('a', TaskStatus.BACKLOG, { text: 'why' })
    )
    expect(screen.queryByTestId('wait-dialog')).not.toBeInTheDocument()
  })

  it('filters tasks by what they wait on', () => {
    mockTasks({
      data: create(ListTasksResponseSchema, {
        tasks: [
          create(TaskSchema, {
            id: 'w1',
            title: 'Owner wait',
            status: TaskStatus.IN_PROGRESS,
            wait: { kind: WaitKind.OWNER, text: 'x' }
          }),
          create(TaskSchema, {
            id: 'w2',
            title: 'Deploy wait',
            status: TaskStatus.READY,
            wait: { kind: WaitKind.DEPLOY, text: 'y' }
          })
        ]
      })
    })
    render(<FactoryClient />)
    fireEvent.change(screen.getByLabelText('Waiting on'), {
      target: { value: String(WaitKind.OWNER) }
    })
    expect(screen.getByRole('button', { name: 'Owner wait' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Deploy wait' })).not.toBeInTheDocument()
    expect(mockReplace).toHaveBeenCalledWith('/factory?wait=owner')
  })

  it('tracks a card drag through start, over and end', async () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Show done tasks' }))
    // Star a drag on the Backlog card.
    const dt = { setData: vi.fn(), effectAllowed: '' }
    const alpha = screen.getByRole('button', { name: 'Alpha' })
    fireEvent.dragStart(alpha, { dataTransfer: dt })
    expect(dt.setData).toHaveBeenCalledWith(expect.any(String), 'a')
    expect(dt.effectAllowed).toBe('move')
    expect(alpha).toHaveAttribute('data-dragging', 'true')
    expect(screen.getByRole('button', { name: 'Beta' })).toHaveAttribute('data-dragging', 'false')
    // Dragging over a column highlights it; the default is cancelled so a drop is allowed.
    expect(fireEvent.dragOver(screen.getByRole('region', { name: 'Done' }))).toBe(false)
    expect(screen.getByRole('region', { name: 'Done' }).className).toContain('ring-accent')
    fireEvent.dragLeave(screen.getByRole('region', { name: 'Done' }))
    expect(screen.getByRole('region', { name: 'Done' }).className).not.toContain('ring-accent')
    fireEvent.dragOver(screen.getByRole('region', { name: 'Done' }))
    fireEvent.dragEnd(alpha)
    expect(alpha).toHaveAttribute('data-dragging', 'false')
    expect(screen.getByRole('region', { name: 'Done' }).className).not.toContain('ring-accent')
  })

  it('does not move a card dropped back onto its own column', async () => {
    mockTasks({ data: board })
    render(<FactoryClient />)
    const dt = { getData: vi.fn(() => 'a'), setData: vi.fn() }
    // Alpha sits in Backlog; dropping there should be a no-op.
    fireEvent.drop(screen.getByRole('region', { name: 'Backlog' }), {
      dataTransfer: dt
    })
    expect(mockMove).not.toHaveBeenCalled()
  })

  it('clears a move error when the next drop works', async () => {
    mockMove.mockRejectedValueOnce(new ConnectError('no', Code.PermissionDenied))
    mockTasks({ data: board })
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Show done tasks' }))
    const dt = { getData: vi.fn(() => 'a'), setData: vi.fn() }
    const done = screen.getByRole('region', { name: 'Done' })
    fireEvent.drop(done, { dataTransfer: dt })
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    fireEvent.drop(done, { dataTransfer: dt })
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
  })

  it('says so when a dropped move is refused', async () => {
    mockMove.mockRejectedValue(new ConnectError('no', Code.PermissionDenied))
    mockTasks({ data: board })
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Show done tasks' }))
    const dt = { getData: vi.fn(() => 'a'), setData: vi.fn() }
    fireEvent.drop(screen.getByRole('region', { name: 'Done' }), {
      dataTransfer: dt
    })
    expect(await screen.findByRole('alert')).toHaveTextContent(/Only you, in the browser/)
  })
})

describe('closing an epic', () => {
  const epicTask = (id: string, labels: string[], status: TaskStatus) =>
    create(TaskSchema, { id, title: id, labels, status })
  const epicBoard = (childStatuses: TaskStatus[]) =>
    create(ListTasksResponseSchema, {
      tasks: [
        epicTask('parent', ['epic', 'epic:reader'], TaskStatus.IN_PROGRESS),
        ...childStatuses.map((s, i) => epicTask(`child${i}`, ['epic:reader'], s))
      ]
    })

  it('offers Close epic on the epic-filtered board once every child is Done', async () => {
    mockQuery = '?label=epic:reader'
    mockTasks({ data: epicBoard([TaskStatus.DONE, TaskStatus.DONE]) })
    render(<FactoryClient />)
    expect(screen.getByText('2 of 2 done')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Close epic' }))
    await waitFor(() => expect(mockMove).toHaveBeenCalledWith('parent', TaskStatus.DONE))
  })

  it('hides the parent from the epic-filtered board and opens it from the toolbar', () => {
    mockQuery = '?label=epic:reader'
    mockTasks({ data: epicBoard([TaskStatus.BACKLOG]) })
    render(<FactoryClient />)
    expect(document.querySelector('[data-task-id="parent"]')).toBeNull()
    expect(document.querySelector('[data-task-id="child0"]')).not.toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Epic: reader' }))
    expect(screen.getByTestId('detail')).toHaveTextContent('parent')
  })

  it('gives the epic parent no card, reaching it only through the epic filter', () => {
    mockTasks({ data: epicBoard([TaskStatus.BACKLOG]) })
    render(<FactoryClient />)
    expect(document.querySelector('[data-task-id="parent"]')).toBeNull()
    expect(document.querySelector('[data-task-id="child0"]')).not.toBeNull()
    // No unfiltered progress or close affordance: the epic has no card.
    expect(screen.queryByText(/of \d+ done/)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Close epic' })).not.toBeInTheDocument()
  })

  it('drops a closed epic from the select until Done is shown', () => {
    mockTasks({
      data: create(ListTasksResponseSchema, {
        tasks: [
          epicTask('old', ['epic', 'epic:old'], TaskStatus.DONE),
          epicTask('oldChild', ['epic:old'], TaskStatus.DONE),
          epicTask('new', ['epic', 'epic:new'], TaskStatus.IN_PROGRESS),
          epicTask('loose', ['epic:loose'], TaskStatus.BACKLOG),
          // A finished spike labelled `epic` doesn't close an epic with open work.
          epicTask('spike', ['epic', 'epic:agents'], TaskStatus.DONE),
          epicTask('slice', ['epic:agents'], TaskStatus.BACKLOG)
        ]
      })
    })
    render(<FactoryClient />)
    const options = () =>
      within(screen.getByLabelText('Epic'))
        .getAllByRole('option')
        .map((o) => o.textContent)
    expect(options()).toEqual(['All epics', 'agents (1)', 'loose (1)', 'new (1)'])
    fireEvent.click(screen.getByRole('button', { name: 'Show done tasks' }))
    expect(options()).toEqual(['All epics', 'agents (2)', 'loose (1)', 'new (1)', 'old (2)'])
  })

  it('counts the Done tasks on the toggle', () => {
    mockTasks({ data: epicBoard([TaskStatus.DONE, TaskStatus.DONE]) })
    render(<FactoryClient />)
    expect(screen.getByRole('button', { name: 'Show done tasks' })).toHaveTextContent('Done 2')
  })

  it('shows no progress for an epic without sub-tasks', () => {
    mockQuery = '?label=epic:reader'
    mockTasks({ data: epicBoard([]) })
    render(<FactoryClient />)
    expect(screen.queryByText(/of \d+ done/)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Close epic' })).not.toBeInTheDocument()
  })

  it('clears an earlier close error when the next close works', async () => {
    mockMove.mockRejectedValueOnce(new Error('boom'))
    mockQuery = '?label=epic:reader'
    mockTasks({ data: epicBoard([TaskStatus.DONE]) })
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Close epic' }))
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Close epic' }))
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
  })

  it('makes room for the Done column when it is shown', () => {
    mockTasks({ data: epicBoard([TaskStatus.DONE]) })
    render(<FactoryClient />)
    const grid = () => screen.getByRole('region', { name: 'Backlog' }).parentElement
    expect(grid()).toHaveClass('grid', 'xl:grid-cols-7')
    fireEvent.click(screen.getByRole('button', { name: 'Show done tasks' }))
    expect(grid()).toHaveClass('grid', 'xl:grid-cols-8')
  })

  it('holds back Close epic while a child is open', () => {
    mockQuery = '?label=epic:reader'
    mockTasks({ data: epicBoard([TaskStatus.DONE, TaskStatus.TESTING]) })
    render(<FactoryClient />)
    expect(screen.getByText('1 of 2 done')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Close epic' })).not.toBeInTheDocument()
  })

  it('says so when closing the epic fails', async () => {
    mockMove.mockRejectedValue(new Error('boom'))
    mockQuery = '?label=epic:reader'
    mockTasks({ data: epicBoard([TaskStatus.DONE]) })
    render(<FactoryClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Close epic' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(/Couldn.t close the epic/)
  })

  describe('search', () => {
    const searchBoard = create(ListTasksResponseSchema, {
      tasks: [
        create(TaskSchema, {
          id: 'T-828',
          title: 'Alpha',
          body: 'signed out',
          status: TaskStatus.BACKLOG
        }),
        create(TaskSchema, { id: 'T-9', title: 'Beta', status: TaskStatus.BACKLOG })
      ]
    })

    beforeEach(() => vi.useFakeTimers())
    afterEach(() => vi.useRealTimers())

    const type = (value: string) => {
      fireEvent.change(screen.getByRole('searchbox', { name: 'Search tasks' }), {
        target: { value }
      })
      act(() => {
        vi.advanceTimersByTime(400)
      })
    }

    it('narrows the board by text and keeps the query in the URL', () => {
      mockTasks({ data: searchBoard })
      render(<FactoryClient />)
      type('signed out')
      expect(screen.queryByText('Beta')).not.toBeInTheDocument()
      expect(screen.getByText('Alpha')).toBeInTheDocument()
      expect(mockReplace).toHaveBeenLastCalledWith('/factory?q=signed+out')
      expect(screen.queryByTestId('detail')).not.toBeInTheDocument()
    })

    it('restores the board and the URL when cleared', () => {
      mockQuery = '?q=beta'
      mockTasks({ data: searchBoard })
      render(<FactoryClient />)
      expect(screen.queryByText('Alpha')).not.toBeInTheDocument()
      type('')
      expect(screen.getByText('Alpha')).toBeInTheDocument()
      expect(mockReplace).toHaveBeenLastCalledWith('/factory')
    })

    it('filters to the task named by an exact id without opening it', () => {
      mockTasks({ data: searchBoard })
      render(<FactoryClient />)
      type('t-828')
      expect(screen.queryByTestId('detail')).not.toBeInTheDocument()
      expect(screen.getByText('Alpha')).toBeInTheDocument()
      expect(screen.queryByText('Beta')).not.toBeInTheDocument()
    })
  })
})
