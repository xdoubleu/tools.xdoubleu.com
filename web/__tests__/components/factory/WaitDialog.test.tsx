import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'

import WaitDialog from '@/components/factory/WaitDialog'
import { TaskSchema, TaskStatus, WaitKind } from '@/lib/gen/factory/v1/factory_pb'

const task = create(TaskSchema, {
  id: 't-1',
  title: 'Fix login',
  status: TaskStatus.BACKLOG
})

const fill = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } })

describe('WaitDialog', () => {
  it('asks for tasks and a reason before it moves, and closes on success', async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined)
    const onClose = vi.fn()
    render(<WaitDialog task={task} onSubmit={onSubmit} onClose={onClose} />)

    expect(screen.getByText('Wait: Fix login')).toBeInTheDocument()
    expect(screen.getByLabelText('Tasks')).toBeInTheDocument()
    const submit = screen.getByRole('button', { name: 'Move to Waiting' })
    expect(submit).toBeDisabled()

    fill('Tasks', 'T-9')
    expect(submit).toBeDisabled()
    fill('Reason', 'needs T-9')
    expect(submit).toBeEnabled()
    fireEvent.click(submit)

    await waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith({
        kind: WaitKind.TASKS,
        taskIds: ['T-9'],
        text: 'needs T-9',
        reviewAt: ''
      })
    )
    await waitFor(() => expect(onClose).toHaveBeenCalled())
  })

  it('hides the tasks field and drops the ids for a non-task wait', async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined)
    render(<WaitDialog task={task} onSubmit={onSubmit} onClose={vi.fn()} />)

    fill('Tasks', 'T-9')
    fireEvent.change(screen.getByLabelText('Waiting on'), {
      target: { value: String(WaitKind.OWNER) }
    })
    expect(screen.queryByLabelText('Tasks')).not.toBeInTheDocument()

    fill('Reason', 'after the runner is stable')
    fill('Look again on', '2026-12-12')
    fireEvent.click(screen.getByRole('button', { name: 'Move to Waiting' }))

    await waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith({
        kind: WaitKind.OWNER,
        taskIds: [],
        text: 'after the runner is stable',
        reviewAt: expect.any(String)
      })
    )
    expect(Date.parse(onSubmit.mock.calls[0][0].reviewAt)).not.toBeNaN()
  })

  it('keeps the dialog open and says so when the move fails', async () => {
    const onSubmit = vi.fn().mockRejectedValue(new Error('network'))
    const onClose = vi.fn()
    render(<WaitDialog task={task} onSubmit={onSubmit} onClose={onClose} />)

    fill('Tasks', 'T-9')
    fill('Reason', 'why')
    fireEvent.click(screen.getByRole('button', { name: 'Move to Waiting' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(/Couldn.t move the task/)
    expect(onClose).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: 'Move to Waiting' })).toBeEnabled()
  })

  it('shows progress while the move is pending', async () => {
    let finish: () => void = () => undefined
    const onSubmit = vi.fn().mockReturnValue(new Promise<void>((resolve) => (finish = resolve)))
    render(<WaitDialog task={task} onSubmit={onSubmit} onClose={vi.fn()} />)

    fill('Tasks', 'T-9')
    fill('Reason', 'why')
    fireEvent.click(screen.getByRole('button', { name: 'Move to Waiting' }))

    expect(await screen.findByRole('button', { name: 'Moving…' })).toBeDisabled()
    finish()
  })

  it('cancels or closes without moving, and handles the submit itself', () => {
    const onSubmit = vi.fn()
    const onClose = vi.fn()
    render(<WaitDialog task={task} onSubmit={onSubmit} onClose={onClose} />)

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    expect(onClose).toHaveBeenCalledTimes(2)

    const form = screen.getByLabelText('Reason').closest('form')
    if (!form) throw new Error('no form')
    // fireEvent returns false when the handler called preventDefault.
    expect(fireEvent.submit(form)).toBe(false)
  })
})
