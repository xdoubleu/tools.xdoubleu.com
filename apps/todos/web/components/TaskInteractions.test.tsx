import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { TaskItem } from './TaskItem'
import { useTaskListKeys } from './useTaskListKeys'

const base = {
  number: 1,
  description: '',
  projectId: '',
  deadline: '',
  recur: '',
  priority: 0,
  done: false,
  labelIds: [],
  subtasks: []
}
const task = (id: string, title: string, dueDate: string) => ({
  ...base,
  id,
  title,
  dueDate
})
const tasks = [task('t1', 'First', '2029-12-28'), task('t2', 'Second', '2029-12-29')]

const visited: string[] = []
const navigate = (href: string) => void visited.push(href)

function List() {
  const selected = useTaskListKeys(tasks, '/', navigate)
  return (
    <ul>
      {tasks.map((one, i) => (
        <TaskItem
          key={one.id}
          task={one}
          projects={[]}
          labels={[]}
          today="2029-12-28"
          list="/"
          current={selected === i}
        />
      ))}
    </ul>
  )
}

const submitted: string[] = []

beforeEach(() => {
  submitted.length = 0
  visited.length = 0
  document.cookie = 'keep-place=; max-age=0'
  sessionStorage.clear()
})

afterEach(() => {
  vi.unstubAllGlobals()
})

function prepare() {
  const view = render(<List />)
  document.querySelectorAll('form').forEach((form) => {
    form.requestSubmit = (button?: HTMLElement) => {
      submitted.push(button?.getAttribute('value') ?? '')
    }
  })
  return view
}

const rows = () => document.querySelectorAll('[data-task-row]')
const key = (value: string, target: Element | Document = document.body) =>
  fireEvent.keyDown(target, { key: value, bubbles: true, cancelable: true })

class TestPointerEvent extends MouseEvent {
  pointerType: string
  constructor(type: string, init: PointerEventInit = {}) {
    super(type, init)
    this.pointerType = init.pointerType ?? ''
  }
}

const swipe = (content: Element, dx: number, pointerType = 'touch', dy = 0) => {
  for (const [type, x, y] of [
    ['pointerdown', 200, 0],
    ['pointermove', 200 + dx / 2, dy / 2],
    ['pointermove', 200 + dx, dy],
    ['pointerup', 200 + dx, dy]
  ] as const) {
    const event = new TestPointerEvent(type, {
      bubbles: true,
      clientX: x,
      clientY: y,
      pointerType
    })
    content.dispatchEvent(event)
  }
}

describe('task list interactions', () => {
  it('selects with j/k, completes with e, and clears with Escape', async () => {
    prepare()
    key('j')
    await waitFor(() => expect(rows()[0]).toHaveAttribute('aria-current', 'true'))
    key('e')
    expect(submitted).toEqual(['complete'])
    key('Escape')
    await waitFor(() => expect(rows()[0]).not.toHaveAttribute('aria-current'))
    key('ArrowUp')
    await waitFor(() => expect(rows()[1]).toHaveAttribute('aria-current', 'true'))
  })

  it('opens the selected task on Enter and navigates with q and g-chords', async () => {
    prepare()
    key('j')
    await waitFor(() => expect(rows()[0]).toHaveAttribute('aria-current', 'true'))
    key('Enter')
    expect(visited[0]).toBe('/task/t1?from=%2F')
    key('q')
    key('g')
    key('t')
    key('g')
    key('u')
    key('g')
    key('i')
    key('?')
    expect(visited).toEqual(['/task/t1?from=%2F', '/new', '/today', '/upcoming', '/', '/help'])
  })

  it('puts the cursor in the quick add field with q when the list has one', () => {
    const quick = document.createElement('input')
    quick.id = 'quick-add'
    document.body.append(quick)
    prepare()
    key('q')
    expect(quick).toHaveFocus()
    expect(visited).toEqual([])
    quick.remove()
  })

  it('ignores keys in a text field and leaves Enter on a focused control', async () => {
    prepare()
    const input = document.createElement('input')
    document.body.append(input)
    key('j', input)
    key('e', input)
    expect(submitted).toEqual([])
    expect(document.querySelector('[aria-current]')).toBeNull()
    key('j')
    await waitFor(() => expect(rows()[0]).toHaveAttribute('aria-current', 'true'))
    const link = document.querySelector<HTMLAnchorElement>('a[href]')!
    key('Enter', link)
    expect(submitted).toEqual([])
    input.remove()
  })

  it('completes on a right swipe and moves to tomorrow on a left swipe', async () => {
    prepare()
    const [first, second] = [...rows()].map((row) => row.querySelector('form')!)
    swipe(first, 120)
    expect(submitted).toEqual(['complete'])
    swipe(first, -120)
    expect(submitted).toEqual(['complete', 'tomorrow'])
    swipe(second, -120)
    expect(submitted).toEqual(['complete', 'tomorrow'])
  })

  it('ignores short swipes, vertical scrolls, the mouse and clicks after a swipe', () => {
    prepare()
    const form = rows()[0].querySelector('form')!
    swipe(form, 5)
    swipe(form, 0, 'touch', 50)
    swipe(form, 120, 'mouse')
    form.dispatchEvent(new TestPointerEvent('pointermove', { bubbles: true, clientX: 210 }))
    form.dispatchEvent(new TestPointerEvent('pointerup', { bubbles: true }))
    expect(submitted).toEqual([])
    swipe(form, 120)
    expect(submitted).toEqual(['complete'])
    const clicked = vi.fn((event: Event) => event.preventDefault())
    const link = document.querySelector<HTMLAnchorElement>('a[href]')!
    link.addEventListener('click', clicked)
    fireEvent.click(link)
    expect(clicked).not.toHaveBeenCalled()
    fireEvent.click(link)
    expect(clicked).toHaveBeenCalledOnce()
  })

  it('shows overdue, priority, subtask counts and the neighbour anchor', () => {
    const extra = {
      ...base,
      id: 't3',
      number: 3,
      title: 'Late',
      dueDate: '2029-12-20',
      priority: 4,
      projectId: 'p1',
      sectionId: 's1',
      labelIds: ['l1'],
      subtasks: [{ id: 's1', title: 'Step', done: true }]
    }
    render(
      <TaskItem
        task={extra}
        projects={[{ id: 'p1', name: 'Work', color: '#ff0000' }]}
        labels={[{ id: 'l1', name: 'home', color: '#ff0000' }]}
        sections={[{ id: 's1', name: 'Now', position: 0, projectId: 'p1' }]}
        today="2029-12-28"
        list="/"
        neighbour="t1"
        current
      />
    )
    expect(screen.getByText('Overdue')).toBeInTheDocument()
    expect(screen.getByText(/P1/)).toBeInTheDocument()
    expect(screen.getByText(/Work · Now · @home · 1\/1/)).toBeInTheDocument()
    expect(document.querySelector<HTMLInputElement>('input[name="anchor"]')?.value).toBe('task-t1')
  })

  it('handles a task without a due date, priority or steps', () => {
    const plain = { ...base, id: 't4', number: 4, title: 'Someday', dueDate: undefined }
    render(<TaskItem task={plain} projects={[]} labels={[]} today="2029-12-28" list="/" />)
    expect(screen.getByText('#4')).toBeInTheDocument()
    expect(document.querySelector<HTMLInputElement>('input[name="anchor"]')?.value).toBe('')
  })
})
