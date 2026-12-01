import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ChatItem } from '@/lib/factory/chat'
import ChatSummaryDialog from '@/components/factory/ChatSummaryDialog'

type Props = Parameters<typeof ChatSummaryDialog>[0]

const agent = (seq: number, text: string): ChatItem => ({ type: 'agent', seq, text })

const send = vi.fn().mockResolvedValue({})
const onPost = vi.fn()

function setup(props: Partial<Props> = {}) {
  const base: Props = {
    open: true,
    state: 'idle',
    items: [],
    send,
    pending: false,
    failed: false,
    onOpenChange: vi.fn(),
    onPost
  }
  const view = render(<ChatSummaryDialog {...base} {...props} />)
  return {
    rerender: (next: Partial<Props>) =>
      view.rerender(<ChatSummaryDialog {...base} {...props} {...next} />)
  }
}

beforeEach(() => {
  vi.clearAllMocks()
  send.mockResolvedValue({})
})

describe('ChatSummaryDialog', () => {
  it('asks the agent for a draft once when it opens idle', () => {
    setup()
    expect(send).toHaveBeenCalledTimes(1)
    expect(send).toHaveBeenCalledWith(expect.stringContaining('Summarise'))
  })

  it('waits for an idle chat before asking, and never asks twice', () => {
    const { rerender } = setup({ state: 'working' })
    expect(send).not.toHaveBeenCalled()
    rerender({ state: 'idle' })
    expect(send).toHaveBeenCalledTimes(1)
    rerender({ state: 'idle', items: [agent(3, 'draft')] })
    expect(send).toHaveBeenCalledTimes(1)
  })

  it('fills in the newest agent text that followed the draft request', async () => {
    const { rerender } = setup({ state: 'idle', items: [agent(1, 'earlier')] })
    rerender({ state: 'working', items: [agent(1, 'earlier'), agent(5, ' We fixed it. ')] })
    rerender({ state: 'idle', items: [agent(1, 'earlier'), agent(5, ' We fixed it. ')] })
    await waitFor(() => expect(screen.getByLabelText('Summary')).toHaveValue('We fixed it.'))
  })

  it('keeps the typed summary when the draft lands afterwards', async () => {
    const { rerender } = setup({ state: 'idle', items: [agent(1, 'earlier')] })
    fireEvent.change(screen.getByLabelText('Summary'), { target: { value: 'mine' } })
    rerender({ state: 'working', items: [agent(1, 'earlier'), agent(5, 'the draft')] })
    rerender({ state: 'idle', items: [agent(1, 'earlier'), agent(5, 'the draft')] })
    expect(screen.getByLabelText('Summary')).toHaveValue('mine')
  })

  it('posts the edited summary, trimmed', () => {
    setup()
    fireEvent.change(screen.getByLabelText('Summary'), { target: { value: '  We fixed it.  ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Post and close' }))
    expect(onPost).toHaveBeenCalledWith('We fixed it.')
  })

  it('posts nothing when the summary is left empty', () => {
    setup()
    fireEvent.click(screen.getByRole('button', { name: 'Post and close' }))
    expect(onPost).toHaveBeenCalledWith('')
  })

  it('shows the failure and keeps the dialog open', () => {
    setup({ failed: true })
    expect(screen.getByText(/didn't go through/)).toBeInTheDocument()
  })
})
