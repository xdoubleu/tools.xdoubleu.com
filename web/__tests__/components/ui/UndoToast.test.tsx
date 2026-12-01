import { act, fireEvent, render, screen } from '@testing-library/react'
import { UndoToast } from '@/components/ui/undo-toast'

describe('UndoToast', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('undoes on tap', () => {
    const onUndo = vi.fn()
    render(<UndoToast message="Task completed" onUndo={onUndo} onDismiss={vi.fn()} />)
    expect(screen.getByRole('status')).toHaveTextContent('Task completed')
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(onUndo).toHaveBeenCalled()
  })

  it('dismisses itself after the duration', () => {
    const onDismiss = vi.fn()
    render(<UndoToast message="m" onUndo={vi.fn()} onDismiss={onDismiss} duration={1000} />)
    act(() => vi.advanceTimersByTime(999))
    expect(onDismiss).not.toHaveBeenCalled()
    act(() => vi.advanceTimersByTime(1))
    expect(onDismiss).toHaveBeenCalledTimes(1)
  })
})
