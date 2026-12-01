import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ChatSocket } from '@/hooks/useChatSocket'

let socket: ChatSocket
vi.mock('@/hooks/useChatSocket', () => ({ useChatSocket: () => socket }))
const actions = {
  send: vi.fn(),
  answer: vi.fn(),
  switchTo: vi.fn(),
  close: vi.fn(),
  attachRepo: vi.fn(),
  handOff: vi.fn()
}
vi.mock('@/hooks/useFactory', () => ({
  useChatActions: () => actions,
  useFactoryRepos: () => ({ data: { repos: [{ id: 'r1', owner: 'o', name: 'n' }] } })
}))

import { MemoryRouter } from 'react-router'
import ChatView from '@/components/factory/ChatView'

function setSocket(state: string, items: ChatSocket['transcript']['items'] = [], connected = true) {
  socket = { state, connected, transcript: { items, cursor: items.length } }
}

const renderView = (chat?: Record<string, string>) =>
  render(
    <MemoryRouter>
      {/* @ts-expect-error -- partial Chat */}
      <ChatView id="c1" chat={chat} onLeave={vi.fn()} />
    </MemoryRouter>
  )

beforeEach(() => {
  vi.clearAllMocks()
  actions.send.mockResolvedValue({})
  actions.answer.mockResolvedValue({})
  actions.switchTo.mockResolvedValue({})
})

describe('ChatView', () => {
  it('attaches a repo to a repo-less chat', async () => {
    setSocket('idle')
    actions.attachRepo.mockResolvedValue({})
    renderView({ state: 'idle', report: '', repoId: '' })
    fireEvent.click(screen.getByRole('button', { name: 'Attach repo' }))
    await waitFor(() => expect(actions.attachRepo).toHaveBeenCalledWith('c1', 'r1'))
  })

  it('says when attaching fails, and hides the control when the chat has a repo', async () => {
    setSocket('idle')
    actions.attachRepo.mockRejectedValue(new Error('no'))
    const { unmount } = renderView({ state: 'idle', report: '', repoId: '' })
    fireEvent.click(screen.getByRole('button', { name: 'Attach repo' }))
    expect(await screen.findByText(/didn't go through/)).toBeInTheDocument()
    unmount()
    renderView({ state: 'idle', report: '', repoId: 'r1' })
    expect(screen.queryByRole('button', { name: 'Attach repo' })).toBeNull()
  })

  it('shows starting until the runner attaches', () => {
    setSocket('', [], false)
    renderView()
    expect(screen.getByText('Starting…')).toBeInTheDocument()
    expect(screen.getByText('Reconnecting…')).toBeInTheDocument()
    expect(screen.getByLabelText('Message')).toBeDisabled()
  })

  it('renders markdown, a collapsed tool line, the plan and errors', () => {
    setSocket('working', [
      { type: 'agent', seq: 1, text: '**bold** text' },
      {
        type: 'tool',
        seq: 2,
        id: 't',
        title: 'Read',
        kind: '',
        status: 'completed',
        detail: 'a.go'
      },
      {
        type: 'plan',
        seq: 3,
        entries: [
          { content: 'one', status: 'completed' },
          { content: 'two', status: 'in_progress' },
          { content: 'three', status: 'pending' }
        ]
      },
      { type: 'user', seq: 4, text: 'hello', answer: true },
      { type: 'error', seq: 5, text: 'boom' }
    ])
    renderView()
    expect(screen.getByText('bold').tagName).toBe('STRONG')
    expect(screen.getByRole('button', { name: /Read · a.go/ })).toBeInTheDocument()
    expect(screen.getByLabelText('Plan').children).toHaveLength(3)
    expect(screen.getByText('hello')).toBeInTheDocument()
    expect(screen.getByText('boom')).toBeInTheDocument()
    expect(screen.getByText('Working')).toBeInTheDocument()
    expect(screen.getByLabelText('Message')).toBeDisabled()
  })

  it('sends a message when idle', async () => {
    setSocket('idle')
    renderView()
    expect(screen.getByText('Ready. Say what you want done.')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Message'), { target: { value: ' read it ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(actions.send).toHaveBeenCalledWith('c1', 'read it'))
    await waitFor(() => expect(screen.getByLabelText('Message')).toHaveValue(''))
  })

  it('answers when asked, and reports a failure', async () => {
    setSocket('asking', [])
    actions.answer.mockRejectedValueOnce(new Error('no'))
    renderView()
    fireEvent.change(screen.getByLabelText('Your answer'), { target: { value: 'yes' } })
    fireEvent.click(screen.getByRole('button', { name: 'Answer' }))
    expect(await screen.findByText(/didn't go through/)).toBeInTheDocument()
    expect(actions.answer).toHaveBeenCalledWith('c1', 'yes', 0)
  })

  it('answers a question card with its id, and the composer answers the pending card', async () => {
    setSocket('asking', [
      {
        type: 'ask',
        seq: 4,
        question: 'A or B?',
        options: ['A', 'B'],
        multi: false,
        answer: null
      }
    ])
    renderView()
    fireEvent.click(screen.getByRole('button', { name: 'B' }))
    await waitFor(() => expect(actions.answer).toHaveBeenCalledWith('c1', 'B', 4))
    fireEvent.change(screen.getByLabelText('Your answer'), { target: { value: 'neither' } })
    fireEvent.click(screen.getByRole('button', { name: 'Answer' }))
    await waitFor(() => expect(actions.answer).toHaveBeenCalledWith('c1', 'neither', 4))
  })

  it('closes after confirming and shows the leftover report', async () => {
    setSocket('idle')
    actions.close.mockResolvedValue({ report: 'Nothing was left on branch x.' })
    renderView()
    fireEvent.click(screen.getByRole('button', { name: 'Close chat' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Close chat', hidden: false }))
    await waitFor(() => expect(actions.close).toHaveBeenCalledWith('c1'))
  })

  it('drafts a summary for a task chat, lets it be edited, and posts it on close', async () => {
    setSocket('idle')
    actions.close.mockResolvedValue({ report: '' })
    const { rerender } = render(
      // @ts-expect-error -- partial Chat
      <ChatView id="c1" chat={{ state: 'idle', report: '', taskId: 't1' }} onLeave={vi.fn()} />
    )
    const view = () =>
      rerender(
        // @ts-expect-error -- partial Chat
        <ChatView id="c1" chat={{ state: 'idle', report: '', taskId: 't1' }} onLeave={vi.fn()} />
      )
    fireEvent.click(screen.getByRole('button', { name: 'Close chat' }))
    await waitFor(() => expect(actions.send).toHaveBeenCalledWith('c1', expect.any(String)))
    setSocket('working')
    view()
    setSocket('idle', [{ type: 'agent', seq: 5, text: ' We fixed it. ' }])
    view()
    const box = await screen.findByLabelText('Summary')
    await waitFor(() => expect(box).toHaveValue('We fixed it.'))
    fireEvent.change(box, { target: { value: 'We fixed it, mostly.' } })
    fireEvent.click(screen.getByRole('button', { name: 'Post and close' }))
    await waitFor(() => expect(actions.close).toHaveBeenCalledWith('c1', 'We fixed it, mostly.'))
  })

  it('closes a task chat without a summary when it is left empty', async () => {
    setSocket('working')
    actions.close.mockResolvedValue({ report: '' })
    render(
      // @ts-expect-error -- partial Chat
      <ChatView id="c1" chat={{ state: 'working', report: '', taskId: 't1' }} onLeave={vi.fn()} />
    )
    fireEvent.click(screen.getByRole('button', { name: 'Close chat' }))
    expect(actions.send).not.toHaveBeenCalled()
    fireEvent.click(await screen.findByRole('button', { name: 'Post and close' }))
    await waitFor(() => expect(actions.close).toHaveBeenCalledWith('c1'))
  })

  it('keeps the dialog and says so when closing fails', async () => {
    setSocket('idle')
    actions.close.mockRejectedValue(new Error('no'))
    renderView()
    fireEvent.click(screen.getByRole('button', { name: 'Close chat' }))
    const buttons = await screen.findAllByRole('button', { name: 'Close chat' })
    fireEvent.click(buttons[buttons.length - 1]!)
    expect(await screen.findByText(/didn't go through/)).toBeInTheDocument()
  })

  it('shows the report of a closed chat from the list', () => {
    setSocket('stopped')
    renderView({ state: 'stopped', report: 'Branch b was left with 1 uncommitted file(s).' })
    expect(screen.getByTestId('chat-report')).toHaveTextContent('left with 1 uncommitted')
    expect(screen.queryByLabelText('Message')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Close chat' })).not.toBeInTheDocument()
  })

  it('falls back when a closed chat has no report', () => {
    setSocket('stopped')
    renderView()
    expect(screen.getByText('No report was recorded.')).toBeInTheDocument()
  })

  it('stays at the bottom as the page grows, unless scrolled up', () => {
    let onResize = () => {}
    const disconnect = vi.fn()
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: () => void) {
          onResize = cb
        }
        observe() {}
        disconnect = disconnect
      }
    )
    const scroll = vi.fn()
    const original = Element.prototype.scrollIntoView
    Element.prototype.scrollIntoView = scroll
    const root = document.documentElement
    const height = vi.spyOn(root, 'scrollHeight', 'get').mockReturnValue(window.innerHeight)
    setSocket('idle')
    const { unmount } = renderView()
    scroll.mockClear()

    height.mockReturnValue(window.innerHeight + 500)
    onResize()
    expect(scroll).toHaveBeenCalledTimes(1)

    onResize()
    expect(scroll).toHaveBeenCalledTimes(1)

    unmount()
    expect(disconnect).toHaveBeenCalled()
    height.mockRestore()
    Element.prototype.scrollIntoView = original
    vi.unstubAllGlobals()
  })

  it('offers to continue on the next harness and shows the divider after the switch', async () => {
    setSocket('limited', [
      {
        type: 'limited',
        seq: 1,
        harness: 'claude_code',
        next: 'opencode',
        resets: '2026-11-28T15:00:00Z',
        resolved: false
      }
    ])
    renderView()
    expect(screen.getByText(/Claude Code hit its usage limit/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Continue on OpenCode' }))
    await waitFor(() => expect(actions.switchTo).toHaveBeenCalledWith('c1', 2))
  })

  it('offers a retry when there is no next harness', async () => {
    setSocket('limited', [
      { type: 'limited', seq: 1, harness: '', next: '', resets: '', resolved: false }
    ])
    renderView()
    fireEvent.click(screen.getByRole('button', { name: 'Retry then' }))
    await waitFor(() => expect(actions.send).toHaveBeenCalledWith('c1', 'Continue.'))
  })

  it('shows the switch divider and hides the offer once resolved', () => {
    setSocket('working', [
      {
        type: 'limited',
        seq: 1,
        harness: 'claude_code',
        next: 'opencode',
        resets: '',
        resolved: true
      },
      { type: 'switch', seq: 2, harness: 'opencode' }
    ])
    renderView()
    expect(screen.getByTestId('chat-switch')).toHaveTextContent('Continued on OpenCode')
    expect(screen.queryByRole('button', { name: /Continue on/ })).toBeNull()
  })

  it('reports a failed switch', async () => {
    actions.switchTo.mockRejectedValue(new Error('x'))
    setSocket('limited', [
      { type: 'limited', seq: 1, harness: '', next: 'opencode', resets: '', resolved: false }
    ])
    renderView()
    fireEvent.click(screen.getByRole('button', { name: 'Continue on OpenCode' }))
    expect(await screen.findByText(/didn't go through/)).toBeInTheDocument()
  })

  describe('hand off as task', () => {
    const chat = {
      id: 'c1',
      state: 'idle',
      report: '',
      repoId: 'r1',
      branch: 'agent/x',
      taskId: ''
    }

    it('offers it only for a chat with a repo', () => {
      setSocket('idle')
      renderView({ ...chat, repoId: '' })
      expect(screen.queryByRole('button', { name: 'Hand off as task' })).toBeNull()
    })

    it('files a new task with the title and note, then shows the branch and task', async () => {
      setSocket('idle')
      actions.handOff.mockResolvedValue({
        chat: { state: 'stopped', report: 'Left x', branch: 'agent/x', handoffTaskId: 't9' }
      })
      renderView(chat)
      fireEvent.click(screen.getByRole('button', { name: 'Hand off as task' }))
      expect(screen.getByText('agent/x')).toBeInTheDocument()
      const submit = screen.getByRole('button', { name: 'Hand off' })
      expect(submit).toBeDisabled()
      fireEvent.change(screen.getByLabelText('New task title'), { target: { value: 'Finish x' } })
      fireEvent.change(screen.getByLabelText('Note'), { target: { value: 'half done' } })
      fireEvent.click(submit)
      await waitFor(() =>
        expect(actions.handOff).toHaveBeenCalledWith('c1', 'Finish x', 'half done')
      )
      const report = await screen.findByTestId('chat-report')
      expect(report).toHaveTextContent('Left x')
      expect(report).toHaveTextContent('Backlog task on branch agent/x')
      expect(screen.getByRole('link', { name: 'Open the task' })).toHaveAttribute(
        'href',
        '/factory?task=t9'
      )
    })

    it("links the chat's own task without asking for a title", async () => {
      setSocket('idle')
      actions.handOff.mockResolvedValue({ chat: { state: 'stopped', handoffTaskId: 't1' } })
      renderView({ ...chat, taskId: 't1' })
      fireEvent.click(screen.getByRole('button', { name: 'Hand off as task' }))
      expect(screen.queryByLabelText('New task title')).toBeNull()
      fireEvent.click(screen.getByRole('button', { name: 'Hand off' }))
      await waitFor(() => expect(actions.handOff).toHaveBeenCalledWith('c1', '', ''))
    })

    it('says so when the hand-off fails', async () => {
      setSocket('idle')
      actions.handOff.mockRejectedValue(new Error('no'))
      renderView({ ...chat, taskId: 't1' })
      fireEvent.click(screen.getByRole('button', { name: 'Hand off as task' }))
      fireEvent.click(screen.getByRole('button', { name: 'Hand off' }))
      expect(await screen.findByText(/Couldn't hand off the chat/)).toBeInTheDocument()
    })
  })
})
