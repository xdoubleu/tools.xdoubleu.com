import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'

const mockComment = vi.fn()
const mockRun = vi.fn()
const mockStop = vi.fn()
const mockAgents = vi.fn()
vi.mock('@/hooks/useFactory', () => ({
  useFactoryTask: vi.fn(),
  useFactoryAgents: () => mockAgents(),
  useFactoryActions: vi.fn(() => ({
    comment: mockComment,
    move: vi.fn(),
    run: mockRun,
    stop: mockStop
  }))
}))
vi.mock('@/components/factory/TaskChats', () => ({
  __esModule: true,
  default: () => <div data-testid="task-chats" />
}))
vi.mock('@/components/factory/JobLog', () => ({
  __esModule: true,
  default: ({ jobId, active }: { jobId: string; active: boolean }) => (
    <div data-testid="job-log">{`${jobId} ${active ? 'active' : 'idle'}`}</div>
  )
}))
vi.mock('@/components/factory/TaskDialog', () => ({
  __esModule: true,
  default: ({ onClose }: { onClose: () => void }) => (
    <button data-testid="edit-dialog" onClick={onClose}>
      close edit
    </button>
  )
}))

import TaskDetail from '@/components/factory/TaskDetail'
import { useFactoryTask } from '@/hooks/useFactory'
import { AgentAccountSchema } from '@/lib/gen/factory/v1/agent_accounts_pb'
import {
  CommentSchema,
  GetTaskResponseSchema,
  Harness,
  JobSchema,
  PullRequestSchema,
  JobStatus,
  TaskPriority,
  TaskSchema,
  TaskSignalSchema,
  TaskStatus
} from '@/lib/gen/factory/v1/factory_pb'

function mockTask(value: { data?: unknown; error?: Error; isLoading?: boolean }) {
  // @ts-expect-error -- partial SWRResponse
  vi.mocked(useFactoryTask).mockReturnValue({ isLoading: false, ...value })
}

const detail = create(GetTaskResponseSchema, {
  task: create(TaskSchema, {
    id: 't-1',
    title: 'Fix login',
    body: 'Steps to reproduce',
    status: TaskStatus.IN_REVIEW,
    priority: TaskPriority.P1,
    labels: ['bug'],
    createdBy: 'human:me'
  }),
  comments: [create(CommentSchema, { id: 'c-1', author: 'human:me', body: 'On it' })]
})

beforeEach(() => {
  vi.clearAllMocks()
  mockAgents.mockReturnValue({ data: undefined })
  mockComment.mockResolvedValue(undefined)
  mockRun.mockResolvedValue(undefined)
  mockStop.mockResolvedValue(undefined)
})

describe('TaskDetail', () => {
  it('shows the task, its body and comments', () => {
    mockTask({ data: detail })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    expect(screen.getByText('Fix login')).toBeInTheDocument()
    expect(screen.getByText('In review · human:me')).toBeInTheDocument()
    expect(screen.getByText('Steps to reproduce')).toBeInTheDocument()
    expect(screen.getByText('bug')).toBeInTheDocument()
    expect(screen.getByText('On it')).toBeInTheDocument()
    expect(screen.queryByLabelText('Source events')).not.toBeInTheDocument()
  })

  it('shows the task chats section', () => {
    mockTask({ data: detail })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    expect(screen.getByTestId('task-chats')).toBeInTheDocument()
  })

  it('shows whether the merged change is live', () => {
    mockTask({ data: detail })
    const { rerender } = render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    expect(screen.queryByTestId('deploy-badge')).not.toBeInTheDocument()

    mockTask({
      data: create(GetTaskResponseSchema, {
        task: create(TaskSchema, { id: 't-1', title: 'Fix login', deployState: 'deployed' })
      })
    })
    rerender(<TaskDetail id="t-1" onClose={vi.fn()} />)
    expect(screen.getByTestId('deploy-badge')).toHaveTextContent('Deployed')
  })

  it("shows a task's source events and whether they are open", () => {
    mockTask({
      data: create(GetTaskResponseSchema, {
        task: create(TaskSchema, {
          id: 't-1',
          title: 'Fix login',
          signals: [
            create(TaskSignalSchema, {
              source: 'sentry',
              externalId: '4501',
              url: 'https://xdoubleu.sentry.io/issues/4501/',
              state: 'open'
            }),
            create(TaskSignalSchema, {
              source: 'dependabot',
              externalId: 'xdoubleu/tools.xdoubleu.com#7',
              state: 'closed'
            })
          ]
        })
      })
    })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    const states = screen.getAllByTestId('signal-state')
    expect(states[0]).toHaveTextContent('Source open')
    expect(states[1]).toHaveTextContent('Source closed')
    expect(screen.getByRole('link', { name: 'sentry 4501' })).toHaveAttribute(
      'href',
      'https://xdoubleu.sentry.io/issues/4501/'
    )
    expect(screen.getByText('dependabot xdoubleu/tools.xdoubleu.com#7')).toBeInTheDocument()
  })

  it('shows the task id and copies it', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, { clipboard: { writeText } })
    const long = create(GetTaskResponseSchema, {
      task: create(TaskSchema, { id: 'T-142', title: 'Long' })
    })
    mockTask({ data: long })
    render(<TaskDetail id="T-142" onClose={vi.fn()} />)
    expect(screen.getByTestId('task-id')).toHaveTextContent('T-142')
    fireEvent.click(screen.getByRole('button', { name: 'Copy id' }))
    await waitFor(() => expect(screen.getByRole('button', { name: 'Copied' })).toBeInTheDocument())
    expect(writeText).toHaveBeenCalledWith('T-142')
    await waitFor(
      () => expect(screen.getByRole('button', { name: 'Copy id' })).toBeInTheDocument(),
      {
        timeout: 3000
      }
    )
  })

  it('says when there is no description or comment', () => {
    const bare = create(GetTaskResponseSchema, {
      task: create(TaskSchema, { id: 't-2', title: 'Bare' })
    })
    mockTask({ data: bare })
    render(<TaskDetail id="t-2" onClose={vi.fn()} />)
    expect(screen.getByText('No description.')).toBeInTheDocument()
    expect(screen.getByText('No comments yet.')).toBeInTheDocument()
  })

  it('shows loading and error states', () => {
    mockTask({ isLoading: true })
    const { unmount } = render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    expect(screen.getByText(/Loading task/)).toBeInTheDocument()
    unmount()

    mockTask({ error: new Error('boom') })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    expect(screen.getByText(/Failed to load the task/)).toBeInTheDocument()
  })

  it('posts a comment and clears the box', async () => {
    mockTask({ data: detail })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    const box = screen.getByLabelText('Add a comment')
    expect(screen.getByRole('button', { name: 'Comment' })).toBeDisabled()
    fireEvent.change(box, { target: { value: 'Looks good' } })
    fireEvent.click(screen.getByRole('button', { name: 'Comment' }))

    await waitFor(() => expect(mockComment).toHaveBeenCalledWith('t-1', 'Looks good'))
    await waitFor(() => expect(box).toHaveValue(''))
  })

  it('keeps the draft and says so when the comment fails', async () => {
    mockComment.mockRejectedValue(new Error('nope'))
    mockTask({ data: detail })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    const box = screen.getByLabelText('Add a comment')
    fireEvent.change(box, { target: { value: 'Looks good' } })
    fireEvent.click(screen.getByRole('button', { name: 'Comment' }))

    expect(await screen.findByText(/Couldn.t post the comment/)).toBeInTheDocument()
    expect(box).toHaveValue('Looks good')
  })

  describe('running the task', () => {
    const withJob = (status: JobStatus) =>
      create(GetTaskResponseSchema, {
        ...detail,
        jobs: [create(JobSchema, { id: 'j-1', status, branch: 'agent/t-1-fix-login' })]
      })

    it('asks for no harness or model', () => {
      mockTask({ data: detail })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.queryByLabelText('Harness')).not.toBeInTheDocument()
      expect(screen.queryByLabelText('Model')).not.toBeInTheDocument()
    })

    it('queues a job from the task alone, with no per-run instructions', async () => {
      mockTask({ data: detail })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.queryByTestId('job-status')).not.toBeInTheDocument()
      expect(screen.queryByLabelText(/Instructions for this run/)).not.toBeInTheDocument()
      expect(screen.queryByLabelText('Reply to the agent')).not.toBeInTheDocument()
      fireEvent.click(screen.getByRole('button', { name: 'Run' }))

      await waitFor(() => expect(mockRun).toHaveBeenCalledWith('t-1'))
    })

    it('handles the submit itself instead of reloading the page', () => {
      mockTask({ data: detail })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      const form = screen.getByRole('button', { name: 'Run' }).closest('form')
      if (!form) throw new Error('no form')
      // fireEvent returns false when a handler called preventDefault.
      expect(fireEvent.submit(form)).toBe(false)
    })

    it('shows the reason the server gives when the run is refused', async () => {
      mockRun.mockRejectedValue(new Error('Not run: the body was edited outside a browser'))
      mockTask({ data: detail })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      fireEvent.click(screen.getByRole('button', { name: 'Run' }))

      expect(await screen.findByText(/edited outside a browser/)).toBeInTheDocument()
    })

    it('clears an earlier refusal on the next try, and the button comes back', async () => {
      mockRun.mockRejectedValueOnce(new Error('Not run: nope'))
      mockTask({ data: detail })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      fireEvent.click(screen.getByRole('button', { name: 'Run' }))
      expect(await screen.findByText(/Not run: nope/)).toBeInTheDocument()

      fireEvent.click(screen.getByRole('button', { name: 'Run' }))
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
      expect(await screen.findByRole('button', { name: 'Run' })).toBeEnabled()
    })

    it('has its own words when the failure carries none', async () => {
      mockRun.mockRejectedValueOnce('plain string')
      mockTask({ data: detail })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      fireEvent.click(screen.getByRole('button', { name: 'Run' }))
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'Couldn’t run the task. Try again.'
      )
    })

    it('shows the newest job and blocks another run while it is active', () => {
      mockTask({ data: withJob(JobStatus.RUNNING) })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.getByTestId('job-status')).toHaveTextContent(
        'Job running · agent/t-1-fix-login'
      )
      expect(screen.getByRole('button', { name: 'Running…' })).toBeDisabled()
    })

    it('lists every pull request of the task with its status', () => {
      const pulls = [
        create(PullRequestSchema, {
          url: 'https://github.com/o/n/pull/7',
          state: 'open',
          ci: 'failing',
          review: 'changes_requested'
        }),
        create(PullRequestSchema, { url: 'https://github.com/o/n/pull/5', state: 'merged' })
      ]
      mockTask({ data: create(GetTaskResponseSchema, { ...detail, pullRequests: pulls }) })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      const lines = screen.getAllByTestId('task-pr')
      expect(lines[0]).toHaveTextContent(
        'Pull request #7 · PR open · CI failing · changes requested'
      )
      expect(lines[1]).toHaveTextContent('Pull request #5 · PR merged')
      expect(screen.getByRole('link', { name: 'Pull request #7' })).toHaveAttribute(
        'href',
        'https://github.com/o/n/pull/7'
      )
    })

    it('shows no pull request section while the task has none', () => {
      mockTask({ data: withJob(JobStatus.RUNNING) })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.queryByTestId('task-pr')).not.toBeInTheDocument()
    })

    it('says which harness and model the job ran on', () => {
      const job = create(JobSchema, {
        id: 'j-1',
        status: JobStatus.RUNNING,
        branch: 'agent/t-1-fix-login',
        harness: Harness.OPENCODE,
        model: 'vendor/model'
      })
      mockTask({ data: create(GetTaskResponseSchema, { ...detail, jobs: [job] }) })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.getByTestId('job-status')).toHaveTextContent(
        'Job running · agent/t-1-fix-login · OpenCode · vendor/model'
      )
    })

    it('stops an active job', async () => {
      mockTask({ data: withJob(JobStatus.RUNNING) })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      fireEvent.click(screen.getByRole('button', { name: 'Stop' }))
      await waitFor(() => expect(mockStop).toHaveBeenCalledWith('t-1'))
      expect(await screen.findByRole('button', { name: 'Stop' })).toBeEnabled()
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    it('shows Stopping… while the stop is in flight', async () => {
      mockStop.mockReturnValue(new Promise(() => {}))
      mockTask({ data: withJob(JobStatus.QUEUED) })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      fireEvent.click(screen.getByRole('button', { name: 'Stop' }))
      expect(await screen.findByRole('button', { name: 'Stopping…' })).toBeDisabled()
    })

    it('says why a stop failed, and has its own words when there are none', async () => {
      mockStop.mockRejectedValueOnce(new Error('this task has no queued or running job'))
      mockTask({ data: withJob(JobStatus.RUNNING) })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      fireEvent.click(screen.getByRole('button', { name: 'Stop' }))
      expect(await screen.findByRole('alert')).toHaveTextContent('no queued or running job')

      mockStop.mockRejectedValueOnce('plain string')
      fireEvent.click(screen.getByRole('button', { name: 'Stop' }))
      await waitFor(() =>
        expect(screen.getByRole('alert')).toHaveTextContent(
          'Couldn\u2019t stop the job. Try again.'
        )
      )
    })

    it('has no Stop button when nothing is running', () => {
      mockTask({ data: withJob(JobStatus.FAILED) })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.queryByRole('button', { name: 'Stop' })).not.toBeInTheDocument()
    })

    it('shows the latest jobs log, followed while it is active', () => {
      mockTask({ data: withJob(JobStatus.RUNNING) })
      const { rerender } = render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.getByTestId('job-log')).toHaveTextContent('j-1 active')

      mockTask({ data: withJob(JobStatus.FAILED) })
      rerender(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.getByTestId('job-log')).toHaveTextContent('j-1 idle')
    })

    it('has no log before the first run', () => {
      mockTask({ data: detail })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.queryByTestId('job-log')).not.toBeInTheDocument()
    })

    it('says when the Claude limit stopped the latest job, and when it lifts', () => {
      const limited = (limitResetsAt: string) =>
        create(GetTaskResponseSchema, {
          ...detail,
          jobs: [
            create(JobSchema, {
              id: 'j-1',
              status: JobStatus.FAILED,
              branch: 'agent/t-1-fix-login',
              limited: true,
              limitResetsAt
            })
          ]
        })
      mockTask({ data: limited('2030-01-02T14:30:00Z') })
      const { rerender } = render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.getByTestId('job-status')).toHaveTextContent(
        'stopped by the Claude limit, resets'
      )

      mockTask({ data: limited('') })
      rerender(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.getByTestId('job-status')).toHaveTextContent('stopped by the Claude limit')
      expect(screen.getByTestId('job-status')).not.toHaveTextContent('resets')
    })

    it('allows another run once the job has finished', () => {
      mockTask({ data: withJob(JobStatus.FAILED) })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      expect(screen.getByTestId('job-status')).toHaveTextContent('Job failed')
      expect(screen.getByRole('button', { name: 'Run' })).toBeEnabled()
    })

    it('says it is queuing while the call is in flight', async () => {
      let finish: () => void = () => undefined
      mockRun.mockReturnValue(new Promise<void>((resolve) => (finish = resolve)))
      mockTask({ data: detail })
      render(<TaskDetail id="t-1" onClose={vi.fn()} />)
      fireEvent.click(screen.getByRole('button', { name: 'Run' }))
      expect(await screen.findByRole('button', { name: 'Queuing…' })).toBeDisabled()
      finish()
    })
  })

  it('opens the edit sheet', () => {
    mockTask({ data: detail })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
    expect(screen.getByTestId('edit-dialog')).toBeInTheDocument()
  })

  it('closes the sheet on Escape', () => {
    mockTask({ data: detail })
    const onClose = vi.fn()
    render(<TaskDetail id="t-1" onClose={onClose} />)
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    expect(onClose).toHaveBeenCalled()
  })

  it('starts with no edit sheet, no alert and no spinner', () => {
    mockTask({ data: detail, error: new Error('refetch'), isLoading: true })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    expect(screen.queryByTestId('edit-dialog')).not.toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.queryByText(/Failed to load/)).not.toBeInTheDocument()
    expect(screen.queryByText(/Loading task/)).not.toBeInTheDocument()
  })

  it('names the sheet generically until the task loads', () => {
    mockTask({ isLoading: true })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    expect(screen.getByText('Task')).toBeInTheDocument()
    expect(screen.getByText('Task details')).toBeInTheDocument()
  })

  it('shows nothing of a response that has no task', () => {
    mockTask({ data: create(GetTaskResponseSchema, {}) })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Add a comment')).not.toBeInTheDocument()
  })

  it('closes the edit sheet again', () => {
    mockTask({ data: detail })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
    fireEvent.click(screen.getByTestId('edit-dialog'))
    expect(screen.queryByTestId('edit-dialog')).not.toBeInTheDocument()
  })

  it('does not post a blank comment, and shows progress while posting', async () => {
    let finish: () => void = () => undefined
    mockComment.mockReturnValue(new Promise<void>((resolve) => (finish = resolve)))
    mockTask({ data: detail })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    const box = screen.getByLabelText('Add a comment')

    fireEvent.change(box, { target: { value: '   ' } })
    expect(screen.getByRole('button', { name: 'Comment' })).toBeDisabled()

    fireEvent.change(box, { target: { value: 'real' } })
    fireEvent.click(screen.getByRole('button', { name: 'Comment' }))
    expect(await screen.findByRole('button', { name: 'Posting…' })).toBeDisabled()
    finish()
    await waitFor(() => expect(screen.getByRole('button', { name: 'Comment' })).toBeDisabled())
  })

  it('clears an earlier failure when the next comment is sent', async () => {
    mockComment.mockRejectedValueOnce(new Error('nope'))
    mockTask({ data: detail })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    const box = screen.getByLabelText('Add a comment')
    fireEvent.change(box, { target: { value: 'x' } })
    fireEvent.click(screen.getByRole('button', { name: 'Comment' }))
    await screen.findByText(/Couldn.t post the comment/)

    fireEvent.click(screen.getByRole('button', { name: 'Comment' }))
    await waitFor(() => expect(screen.queryByText(/Couldn.t post/)).not.toBeInTheDocument())
  })

  it('handles the comment form submit itself, without a page reload', () => {
    mockTask({ data: detail })
    render(<TaskDetail id="t-1" onClose={vi.fn()} />)
    const form = screen.getByLabelText('Add a comment').closest('form')
    if (!form) throw new Error('no form')
    // fireEvent returns false when the handler called preventDefault.
    expect(fireEvent.submit(form)).toBe(false)
  })

  it('shows agent actors by account name', () => {
    mockAgents.mockReturnValue({
      data: { accounts: [create(AgentAccountSchema, { userId: 'u-7', name: 'Overnight agent' })] }
    })
    const byAgent = create(GetTaskResponseSchema, {
      task: create(TaskSchema, {
        id: 't-3',
        title: 'Agent work',
        status: TaskStatus.IN_REVIEW,
        createdBy: 'agent:u-7'
      }),
      comments: [create(CommentSchema, { id: 'c-9', author: 'agent:u-7', body: 'Done' })]
    })
    mockTask({ data: byAgent })
    render(<TaskDetail id="t-3" onClose={vi.fn()} />)
    expect(screen.getByText('In review · Overnight agent')).toBeInTheDocument()
    expect(screen.getByText('Overnight agent', { selector: 'p' })).toBeInTheDocument()
  })

  it('closes from the close button', () => {
    mockTask({ data: detail })
    const onClose = vi.fn()
    render(<TaskDetail id="t-1" onClose={onClose} />)
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(onClose).toHaveBeenCalled()
  })
})
