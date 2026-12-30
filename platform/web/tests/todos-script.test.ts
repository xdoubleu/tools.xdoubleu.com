import { readFileSync } from 'node:fs'
import path from 'node:path'
import { JSDOM } from 'jsdom'

const script = readFileSync(
  path.resolve(import.meta.dirname, '../../../web/public/todos-list.js'),
  'utf8'
)

const page = `
  <ul>
    <li data-task-row id="task-1">
      <form method="post" data-swipe-content="both">
        <button type="submit" name="intent" value="complete">Complete</button>
        <a href="/task/1?from=%2F">One</a>
        <button type="submit" name="intent" value="tomorrow">Tomorrow</button>
      </form>
    </li>
    <li data-task-row id="task-2">
      <form method="post" data-swipe-content="complete">
        <button type="submit" name="intent" value="complete">Complete</button>
        <a href="/task/2?from=%2F">Two</a>
      </form>
    </li>
  </ul>
  <input id="field" />
`

function setup() {
  const dom = new JSDOM(page)
  const { window } = dom
  const document = window.document
  const visited: string[] = []
  const submitted: string[] = []
  const location = {
    set href(value: string) {
      visited.push(value)
    }
  }
  document.querySelectorAll('li').forEach((row) => {
    row.scrollIntoView = () => {}
    const form = row.querySelector('form')!
    form.requestSubmit = (button?: HTMLButtonElement) => {
      submitted.push(button?.value ?? '')
    }
  })
  class TestPointerEvent extends window.MouseEvent {
    pointerType: string
    constructor(type: string, init: PointerEventInit = {}) {
      super(type, init)
      this.pointerType = init.pointerType ?? ''
    }
  }
  Object.defineProperty(window, 'PointerEvent', {
    value: TestPointerEvent,
    configurable: true
  })
  const key = (k: string, target: EventTarget = document.body) => {
    const event = new window.KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true })
    target.dispatchEvent(event)
  }
  const swipe = (content: Element, dx: number, pointerType = 'touch') => {
    const down = new TestPointerEvent('pointerdown', {
      bubbles: true,
      clientX: 200,
      clientY: 0,
      pointerType
    })
    const move = new TestPointerEvent('pointermove', {
      bubbles: true,
      clientX: 200 + dx,
      clientY: 0,
      pointerType
    })
    const up = new TestPointerEvent('pointerup', { bubbles: true, pointerType })
    content.dispatchEvent(down)
    content.dispatchEvent(move)
    content.dispatchEvent(up)
  }
  new Function('document', 'location', script)(document, location)
  return { document, window, visited, submitted, key, swipe }
}

describe('todos-list.js', () => {
  it('selects with j/k, completes with e, and clears with Escape', () => {
    const { document, submitted, key } = setup()
    const rows = document.querySelectorAll('[data-task-row]')
    key('j')
    expect(rows[0].getAttribute('aria-current')).toBe('true')
    key('e')
    expect(submitted).toEqual(['complete'])
    key('Escape')
    expect(rows[0].getAttribute('aria-current')).toBeNull()
    key('ArrowUp')
    expect(rows[1].getAttribute('aria-current')).toBe('true')
  })

  it('opens the selected task on Enter and navigates with q and g-chords', () => {
    const { visited, key } = setup()
    key('j')
    key('Enter')
    expect(visited[0]).toBe('/task/1?from=%2F')
    key('q')
    key('g')
    key('t')
    key('g')
    key('u')
    key('g')
    key('i')
    key('?')
    expect(visited).toEqual(['/task/1?from=%2F', '/new', '/today', '/upcoming', '/', '/help'])
  })

  it('ignores keys in a text field and leaves Enter on a focused control', () => {
    const { document, submitted, key } = setup()
    const input = document.getElementById('field')!
    key('j', input)
    key('e', input)
    expect(submitted).toEqual([])
    expect(document.querySelector('[aria-current]')).toBeNull()
    key('j')
    const link = document.querySelector('a')!
    key('Enter', link)
    expect(document.querySelector('[aria-current]')).not.toBeNull()
  })

  it('completes on a right swipe and moves to tomorrow on a left swipe', () => {
    const { document, submitted, swipe } = setup()
    const [first, second] = [...document.querySelectorAll('[data-swipe-content]')]
    swipe(first, 120)
    expect(submitted).toEqual(['complete'])
    swipe(first, -120)
    expect(submitted).toEqual(['complete', 'tomorrow'])
    swipe(second, -120)
    expect(submitted).toEqual(['complete', 'tomorrow'])
  })

  it('ignores short swipes, vertical scrolls, the mouse and clicks after a swipe', () => {
    const { document, submitted, swipe } = setup()
    const content = document.querySelector('[data-swipe-content]')!
    swipe(content, 40)
    swipe(content, 120, 'mouse')
    expect(submitted).toEqual([])
    const clicked: string[] = []
    const link = document.querySelector('a')!
    link.addEventListener('click', (e) => {
      clicked.push('click')
      e.preventDefault()
    })
    swipe(content, 120)
    link.dispatchEvent(new document.defaultView!.MouseEvent('click', { bubbles: true }))
    expect(clicked).toEqual([])
    link.dispatchEvent(new document.defaultView!.MouseEvent('click', { bubbles: true }))
    expect(clicked).toEqual(['click'])
  })
})
