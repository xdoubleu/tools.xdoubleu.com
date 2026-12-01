import { fireEvent, render, screen } from '@testing-library/react'
import SwipeRow from '@/components/todos/SwipeRow'

// jsdom has no PointerEvent, so the coordinates and type would be dropped.
class TestPointerEvent extends MouseEvent {
  pointerType: string
  constructor(type: string, init: PointerEventInit = {}) {
    super(type, init)
    this.pointerType = init.pointerType ?? ''
  }
}

function setup() {
  const onSwipe = vi.fn()
  render(
    <SwipeRow completeLabel="Done" rescheduleLabel="Tomorrow" onSwipe={onSwipe}>
      <span>row</span>
    </SwipeRow>
  )
  return { onSwipe, target: screen.getByText('row').parentElement! }
}

function drag(
  target: HTMLElement,
  from: [number, number],
  to: [number, number],
  pointerType = 'touch'
) {
  fireEvent(
    target,
    new TestPointerEvent('pointerdown', {
      bubbles: true,
      clientX: from[0],
      clientY: from[1],
      pointerType
    })
  )
  fireEvent(
    target,
    new TestPointerEvent('pointermove', {
      bubbles: true,
      clientX: to[0],
      clientY: to[1],
      pointerType
    })
  )
  fireEvent(target, new TestPointerEvent('pointerup', { bubbles: true, pointerType }))
}

describe('SwipeRow', () => {
  beforeAll(() => vi.stubGlobal('PointerEvent', TestPointerEvent))
  afterAll(() => vi.unstubAllGlobals())

  it('completes on a long right swipe', () => {
    const { onSwipe, target } = setup()
    drag(target, [0, 0], [120, 2])
    expect(onSwipe).toHaveBeenCalledWith('complete')
  })

  it('reschedules on a long left swipe', () => {
    const { onSwipe, target } = setup()
    drag(target, [200, 0], [100, 0])
    expect(onSwipe).toHaveBeenCalledWith('reschedule')
  })

  it('follows the finger and tints the revealed side', () => {
    const { target } = setup()
    const move = (clientX: number) =>
      fireEvent(
        target,
        new TestPointerEvent('pointermove', { bubbles: true, clientX, pointerType: 'touch' })
      )
    fireEvent(
      target,
      new TestPointerEvent('pointerdown', { bubbles: true, clientX: 200, pointerType: 'touch' })
    )
    move(320)
    expect(target).toHaveStyle({ transform: 'translateX(120px)' })
    expect(screen.getByText('Done').parentElement).toHaveClass('bg-success')
    move(80)
    expect(screen.getByText('Tomorrow').parentElement).toHaveClass('bg-accent')
    fireEvent(target, new TestPointerEvent('pointerup', { bubbles: true, pointerType: 'touch' }))
  })

  it('ignores short swipes, vertical scrolls and the mouse', () => {
    const { onSwipe, target } = setup()
    drag(target, [0, 0], [40, 0])
    drag(target, [0, 0], [30, 120])
    drag(target, [0, 0], [120, 0], 'mouse')
    expect(onSwipe).not.toHaveBeenCalled()
  })

  it('swallows the click that follows a swipe, but not the next tap', () => {
    const onClick = vi.fn()
    const onSwipe = vi.fn()
    render(
      <SwipeRow completeLabel="Done" rescheduleLabel="Tomorrow" onSwipe={onSwipe}>
        <button type="button" onClick={onClick}>
          row
        </button>
      </SwipeRow>
    )
    const button = screen.getByRole('button', { name: 'row' })
    drag(button.parentElement!, [0, 0], [120, 2])
    expect(onSwipe).toHaveBeenCalledWith('complete')
    fireEvent.click(button)
    expect(onClick).not.toHaveBeenCalled()
    fireEvent.click(button)
    expect(onClick).toHaveBeenCalledTimes(1)
  })

  it('drops the gesture on cancel', () => {
    const { onSwipe, target } = setup()
    fireEvent(
      target,
      new TestPointerEvent('pointerdown', { bubbles: true, clientX: 0, pointerType: 'touch' })
    )
    fireEvent(
      target,
      new TestPointerEvent('pointermove', { bubbles: true, clientX: 120, pointerType: 'touch' })
    )
    fireEvent(target, new TestPointerEvent('pointercancel', { bubbles: true }))
    fireEvent(target, new TestPointerEvent('pointerup', { bubbles: true, pointerType: 'touch' }))
    expect(onSwipe).not.toHaveBeenCalled()
  })
})
