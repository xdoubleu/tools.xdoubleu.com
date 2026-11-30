import { fireEvent, render, screen, waitFor } from '@testing-library/react'

const handOff = vi.fn()
vi.mock('@/hooks/useFactory', () => ({ useChatActions: () => ({ handOff }) }))

import { create } from '@bufbuild/protobuf'
import { ChatSchema } from '@/lib/gen/factory/v1/factory_pb'
import ChatHandOffDialog from '@/components/factory/ChatHandOffDialog'

const renderDialog = (branch = '') => {
  const onClose = vi.fn()
  const onHandedOff = vi.fn()
  render(
    <ChatHandOffDialog
      chat={create(ChatSchema, { id: 'c1', taskId: 't1', branch })}
      onClose={onClose}
      onHandedOff={onHandedOff}
    />
  )
  return { onClose, onHandedOff }
}

beforeEach(() => vi.clearAllMocks())

describe('ChatHandOffDialog', () => {
  it('says there is no branch yet', () => {
    renderDialog()
    expect(screen.getByText('none yet')).toBeInTheDocument()
  })

  it('closes on cancel and when the hand-off returns no chat', async () => {
    const { onClose, onHandedOff } = renderDialog('agent/x')
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(onClose).toHaveBeenCalledTimes(1)
    handOff.mockResolvedValue({})
    fireEvent.click(screen.getByRole('button', { name: 'Hand off' }))
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(2))
    expect(onHandedOff).not.toHaveBeenCalled()
  })

  it('closes on Escape', () => {
    const { onClose } = renderDialog()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    expect(onClose).toHaveBeenCalled()
  })
})
