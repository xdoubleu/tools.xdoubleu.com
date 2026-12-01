import { fireEvent, render, screen, waitFor } from '@testing-library/react'

const start = vi.fn()
const push = vi.fn()
const chats = vi.fn()
const runners = vi.fn()
vi.mock('@/hooks/useFactory', () => ({
  useChatActions: () => ({ start }),
  useFactoryChats: () => chats(),
  useFactoryRunners: () => runners()
}))
vi.mock('@/hooks/navigation', () => ({ useRouter: () => ({ push }) }))

import TaskChats from '@/components/factory/TaskChats'

// @ts-expect-error -- partial Task
const task: Task = { id: 't1', repoId: 'r1' }
// @ts-expect-error -- partial Task
const taskWithoutRepo: Task = { id: 't1', repoId: '' }
type Task = Parameters<typeof TaskChats>[0]['task']

const online = { data: { runners: [{ id: 'run1', online: true, revokedAt: '' }] } }

beforeEach(() => {
  vi.clearAllMocks()
  chats.mockReturnValue({ data: { chats: [] } })
  runners.mockReturnValue(online)
  start.mockResolvedValue({ id: 'c9' })
})

describe('TaskChats', () => {
  it('starts a chat on the task and opens it', async () => {
    render(<TaskChats task={task} />)
    fireEvent.click(screen.getByRole('button', { name: 'Chat' }))
    await waitFor(() => expect(start).toHaveBeenCalledWith('r1', expect.any(Number), 'run1', 't1'))
    expect(push).toHaveBeenCalledWith('/factory/chat?chat=c9')
  })

  it('lists only the chats of this task', () => {
    chats.mockReturnValue({
      data: {
        chats: [
          { id: 'c1', taskId: 't1', state: 'idle', lastMessage: 'look at it' },
          { id: 'c2', taskId: 't1', state: 'stopped', lastMessage: '' },
          { id: 'c3', taskId: 'other', state: 'idle', lastMessage: 'elsewhere' }
        ]
      }
    })
    render(<TaskChats task={task} />)
    expect(screen.getAllByTestId('task-chat')).toHaveLength(2)
    expect(screen.queryByText('elsewhere')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Resume' }))
    expect(push).toHaveBeenCalledWith('/factory/chat?chat=c1')
    fireEvent.click(screen.getByRole('button', { name: 'View' }))
    expect(push).toHaveBeenCalledWith('/factory/chat?chat=c2')
  })

  it('says so when no runner is online', () => {
    runners.mockReturnValue({ data: { runners: [] } })
    render(<TaskChats task={task} />)
    expect(screen.getByText(/No runner is online/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Chat' })).toBeDisabled()
  })

  it('reports a chat that fails to start', async () => {
    start.mockRejectedValue(new Error('no'))
    render(<TaskChats task={task} />)
    fireEvent.click(screen.getByRole('button', { name: 'Chat' }))
    expect(await screen.findByText(/Couldn't start the chat/)).toBeInTheDocument()
    expect(push).not.toHaveBeenCalled()
  })

  it('shows the chat starting and blocks a second tap', async () => {
    let resolveStart: (chat: { id: string }) => void = () => {}
    start.mockReturnValue(new Promise((resolve) => (resolveStart = resolve)))
    render(<TaskChats task={task} />)
    fireEvent.click(screen.getByRole('button', { name: 'Chat' }))
    expect(screen.getByRole('button', { name: 'Starting…' })).toBeDisabled()
    resolveStart({ id: 'c9' })
    await waitFor(() => expect(push).toHaveBeenCalledWith('/factory/chat?chat=c9'))
  })

  it('disables the chat button when the task has no repo', () => {
    render(<TaskChats task={taskWithoutRepo} />)
    expect(screen.getByRole('button', { name: 'Chat' })).toBeDisabled()
  })

  it('lists nothing before the chats load', () => {
    chats.mockReturnValue({ data: undefined })
    render(<TaskChats task={task} />)
    expect(screen.queryByTestId('task-chat')).not.toBeInTheDocument()
  })
})
