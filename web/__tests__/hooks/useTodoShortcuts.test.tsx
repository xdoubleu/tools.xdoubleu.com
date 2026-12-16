import { fireEvent, renderHook } from '@testing-library/react'
import { useRouter } from '@/hooks/navigation'
import { useTodoShortcuts } from '@/hooks/useTodoShortcuts'

describe('useTodoShortcuts', () => {
  it.each([
    ['i', '/todos'],
    ['t', '/todos/today'],
    ['u', '/todos/upcoming']
  ])('goes to %s after g', (k, href) => {
    const onAction = vi.fn()
    renderHook(() => useTodoShortcuts(true, onAction))
    fireEvent.keyDown(document.body, { key: 'g' })
    fireEvent.keyDown(document.body, { key: k })
    expect(useRouter().push).toHaveBeenCalledWith(href)
    expect(onAction).not.toHaveBeenCalled()
  })

  it('does nothing while disabled', () => {
    const onAction = vi.fn()
    renderHook(() => useTodoShortcuts(false, onAction))
    fireEvent.keyDown(document.body, { key: 'q' })
    expect(onAction).not.toHaveBeenCalled()
  })
})
