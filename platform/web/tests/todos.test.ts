import { addDays } from '../../../apps/todos/web/lib/format'
import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const zone = 'Europe/Brussels'
// The clock stands still, or a run around midnight sees two days. It is already the
// next day in Brussels, not yet in UTC.
const now = Temporal.Instant.from('2029-12-27T23:30:00Z')
const today = '2029-12-28'
const tomorrow = addDays(today, 1)

const milk = {
  id: 't1',
  title: 'Buy milk',
  description: '2 litres',
  projectId: 'p1',
  dueDate: addDays(today, -1),
  deadline: '2030-01-05',
  recur: 'every 3 days',
  priority: 4,
  done: false,
  labelIds: ['l1'],
  subtasks: [
    { id: 's1', title: 'Find a bag', done: true },
    { id: 's2', title: 'Go to the shop', done: false }
  ]
}
const call = { ...milk, id: 't2', title: 'Call mum', dueDate: today, priority: 1, subtasks: [] }
const fields = {
  title: 'Buy milk',
  description: '2 litres',
  projectId: 'p1',
  dueDate: milk.dueDate,
  deadline: '2030-01-05',
  recur: 'every 3 days',
  priority: 4,
  labelIds: ['l1']
}

const TASK = 'GET /todos/tasks/t1'
const SAVE = 'PUT /todos/tasks/t1'
const DONE = 'PUT /todos/tasks/t1/done'
const PROJECTS = 'GET /todos/projects'
const LABELS = 'GET /todos/labels'
const ADD = 'POST /todos/quick-add'
const PREVIEW = 'POST /todos/quick-add/preview'
const list = (query: string) => `GET /todos/tasks?${query}&today=${today}`

const visitor = { Cookie: `time_zone=${encodeURIComponent(zone)}`, 'X-User-Id': 'u1' }
const get = (path: string, headers = {}) =>
  handle(new Request(site + path, { headers: { ...visitor, ...headers } }))
const page = async (path: string) => (await get(path)).text()
const post = (path: string, form: Record<string, string> | string[][]) =>
  handle(
    new Request(site + path, {
      method: 'POST',
      body: new URLSearchParams(form),
      headers: visitor
    })
  )
const leadsTo = (res: Response) => res.headers.get('location')
const sent = (what: string) => api.calls.filter((c) => c.what === what).map((c) => c.body)

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('todos')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [list('view=inbox')]: [milk, call],
    [list('view=today')]: [milk, call],
    [list('view=upcoming')]: [],
    [list('projectId=p1')]: [milk],
    [list('labelId=l1')]: [milk],
    [PROJECTS]: [{ id: 'p1', name: 'Home', color: 'red' }],
    [LABELS]: [{ id: 'l1', name: 'errand', color: '' }],
    [TASK]: milk,
    [SAVE]: milk,
    [DONE]: milk
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
  vi.spyOn(Temporal.Now, 'plainDateISO').mockImplementation((timeZone = 'UTC') =>
    now.toZonedDateTimeISO(timeZone).toPlainDate()
  )
})

describe('a list of tasks', () => {
  it.each([
    ['/', 'Inbox'],
    ['/today', 'Today'],
    ['/project/p1', 'Home'],
    ['/label/l1', 'errand']
  ])('is on %s, called %s', async (path, title) => {
    const html = await page(path)
    expect(html).toMatch(new RegExp(`<h1[^>]*>${title}</h1>`))
    expect(html).toContain('Buy milk')
    expect(html).toContain('Yesterday · Home · @errand · 1/2')
    expect(html).toContain('>Overdue</span>')
    expect(html).toContain('>P1</span>')
  })

  it('asks as the visitor, for the day it is where they are', async () => {
    const html = await page('/today')
    const asked = api.calls.find((c) => c.what === list('view=today'))
    expect(asked?.headers['x-user-id']).toBe('u1')
    expect(html).toContain('by the clock in Europe/Brussels')
  })

  it('shows the way when it is empty', async () => {
    const html = await page('/upcoming')
    expect(html).toContain('Nothing here.')
    expect(html).toMatch(/<a [^>]*href="\/new"[^>]*>Add a task/)
  })

  it('does not exist for an unknown project', async () => {
    expect((await get('/project/other')).status).toBe(404)
    expect((await get('/label/other')).status).toBe(404)
  })

  it('has a menu that shows where they are, and the icon of Todos', async () => {
    const html = await page('/today')
    expect(html).toMatch(/<a href="\/today" aria-current="page"/)
    expect(html).toMatch(/<link rel="icon" href="[^"]*todos\/web\/icon\.svg"/)
  })

  it('has swipe markers and the list script, still with plain form buttons', async () => {
    const html = await page('/today')
    expect(html).toContain('data-task-row')
    expect(html).toContain('data-swipe-content="both"')
    expect(html).toContain('src="/todos-list.js"')
    expect(html).toContain('Done')
    expect(html).toContain('Tomorrow')
  })

  it('shows the keyboard shortcuts and swipe help on /help', async () => {
    const res = await get('/help')
    expect(res.status).toBe(200)
    const html = await res.text()
    expect(html).toMatch(/<h1[^>]*>Keyboard shortcuts<\/h1>/)
    expect(html).toContain('Quick add task')
    expect(html).toContain('g then u')
    expect(html).toContain('Swipe a task right')
    expect(html).toContain('Swipe a task left')
    const lists = await page('/lists')
    expect(lists).toContain('href="/help"')
  })
})

describe('completing a task', () => {
  it('is one button, which needs no script', async () => {
    const html = await page('/today')
    expect(html).toMatch(/<form[^>]* action="\/today" method="post"/)
    expect(html).toMatch(/<button[^>]* value="complete" aria-label="Complete Buy milk"/)
    // The task to land on is the next one, or for the last the one before.
    const anchors = [...html.matchAll(/name="anchor" value="([^"]*)"/g)].map((m) => m[1])
    expect(anchors).toEqual(['task-t2', 'task-t1'])
    expect(html).toContain('id="task-t2"')
  })

  it('goes back to the same place in the list, and offers to undo it', async () => {
    const res = await post('/today', { intent: 'complete', id: 't1', anchor: 'task-t2' })
    expect(sent(DONE)).toEqual([{ done: true }])
    expect(leadsTo(res)).toBe('/today?done=t1#task-t2')

    api.answers[TASK] = { ...milk, done: true }
    const html = await page('/today?done=t1')
    expect(html).toContain('Completed “Buy milk”')
    expect(html).toMatch(/value="reopen"[^>]*>Undo/)
  })

  it('leaves the place to the script when that cleared the field', async () => {
    const res = await post('/', { intent: 'complete', id: 't1', anchor: '' })
    expect(leadsTo(res)).toBe('/?done=t1')
  })

  it('can be undone, after which the notice is gone', async () => {
    const res = await post('/', { intent: 'reopen', id: 't1', anchor: 'task-t1' })
    expect(sent(DONE)).toEqual([{ done: false }])
    expect(leadsTo(res)).toBe('/#task-t1')
    expect(await page('/?done=t1')).not.toContain('Undo')
  })

  it('only follows an anchor that is one', async () => {
    const res = await post('/', { intent: 'reopen', id: 't1', anchor: 'x" y' })
    expect(leadsTo(res)).toBe('/')
  })
})

describe('moving a task to tomorrow', () => {
  it('changes only its day, and can be undone', async () => {
    const res = await post('/project/p1', { intent: 'tomorrow', id: 't1', anchor: '' })
    expect(sent(SAVE)).toEqual([{ ...fields, dueDate: tomorrow }])
    expect(leadsTo(res)).toBe(`/project/p1?moved=t1&from=${milk.dueDate}`)

    api.answers[TASK] = { ...milk, dueDate: tomorrow }
    const html = await page(`/?moved=t1&from=${milk.dueDate}`)
    expect(html).toContain('Moved “Buy milk” to tomorrow')
    expect(html).toContain(`name="due" value="${milk.dueDate}"`)
    expect(html).toMatch(/value="plan"[^>]*>Undo/)

    await post('/', { intent: 'plan', id: 't1', due: milk.dueDate })
    expect(sent(SAVE)[1]).toEqual(fields)
  })

  it('remembers that it had no day', async () => {
    api.answers[TASK] = { ...milk, dueDate: undefined }
    const res = await post('/', { intent: 'tomorrow', id: 't1' })
    expect(leadsTo(res)).toBe('/?moved=t1&from=')
    await post('/', { intent: 'plan', id: 't1', due: '' })
    expect(sent(SAVE)[1]).not.toHaveProperty('dueDate')
  })

  it('says nothing about a task planned otherwise since', async () => {
    expect(await page('/?moved=t1&from=')).not.toContain('Undo')
  })

  it('is not offered for a task that is due tomorrow', async () => {
    api.answers[list('view=inbox')] = [{ ...call, dueDate: tomorrow, labelIds: [] }]
    const html = await page('/')
    expect(html).toContain('Tomorrow · Home')
    expect(html).not.toContain('value="tomorrow"')
  })
})

describe('a button that does not exist', () => {
  it.each(['/', '/task/t1'])('is refused on %s', async (path) => {
    expect((await post(path, { intent: 'nope' })).status).toBe(400)
  })
})

describe('adding a task', () => {
  it('goes back to the list they came from', async () => {
    const html = await (await get('/new', { Referer: `${site}/today?done=t1` })).text()
    expect(html).toContain('name="back" value="/today"')
    expect(html).toContain('in Europe/Brussels')

    const res = await post('/new', { line: ' Pay rent p1 ', back: '/today' })
    expect(sent(ADD)).toEqual([{ text: 'Pay rent p1', today }])
    expect(leadsTo(res)).toBe('/today')
  })

  it.each(['', 'https://evil.test/todos/new', 'nonsense'])(
    'goes to the Inbox after coming from "%s"',
    async (Referer) => {
      const html = await (await get('/new', { Referer })).text()
      expect(html).toContain('name="back" value="/"')
      const res = await post('/new', { line: 'x', back: Referer })
      expect(leadsTo(res)).toBe('/')
    }
  )

  it('can be previewed first', async () => {
    api.answers[PREVIEW] = {
      title: 'Pay rent',
      project: 'home',
      labels: ['bills'],
      priority: 4,
      dueDate: '2030-01-05',
      deadline: '2030-01-06',
      recur: 'every thursday'
    }
    const line = 'Pay rent #home'
    const html = await (await post('/new', { line, back: '/today', intent: 'preview' })).text()
    for (const part of [
      '#home',
      '@bills',
      'P1',
      'Due 5 Jan 2030',
      'Deadline 6 Jan 2030',
      'Repeats every thursday'
    ]) {
      expect(html).toContain(`>${part}</span>`)
    }
    expect(html).toContain('value="Pay rent #home"')
    expect(html).toContain('name="back" value="/today"')
    expect(sent(ADD)).toEqual([])
  })

  it('previews a line with only shortcuts', async () => {
    api.answers[PREVIEW] = { title: '', labels: [], priority: 0 }
    const res = await post('/new', { line: 'p4', intent: 'preview' })
    expect(await res.text()).toContain('Still needs a title')
  })

  it('says what is wrong, keeping what was typed', async () => {
    expect((await post('/new', { line: ' ' })).status).toBe(400)
    api.failures[ADD] = 422
    const res = await post('/new', { line: '#home' })
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain('It needs a title')
    expect(html).toContain('value="#home"')
    api.failures[ADD] = 500
    expect((await post('/new', { line: 'x' })).status).toBe(500)
  })
})

describe('one task', () => {
  const path = '/task/t1?from=%2Ftoday'

  it('shows everything about it', async () => {
    const html = await page(path)
    expect(html).toMatch(/<a [^>]*href="\/today"[^>]*>Today<\/a>/)
    expect(html).toContain('2 litres</textarea>')
    expect(html).toMatch(/<option value="p1" selected=""/)
    expect(html).toMatch(/<option value="4" selected=""/)
    expect(html).toContain(`value="${milk.dueDate}"`)
    expect(html).toContain('value="every 3 days"')
    expect(html).toMatch(/<input[^>]*name="label"[^>]*checked=""[^>]*value="l1"/)
    expect(html).toContain('aria-label="Reopen Find a bag"')
    expect(html).toContain('aria-label="Complete Go to the shop"')
  })

  it('leads back to the Inbox when it is unclear where they came from', async () => {
    const html = await page('/task/t1?from=https://evil.test')
    expect(html).toMatch(/<a [^>]*href="\/"[^>]*>Inbox<\/a>/)
  })

  it('is saved as a whole, and then back to the list', async () => {
    const res = await post(path, [
      ['title', ' Buy oat milk '],
      ['description', ''],
      ['project', ''],
      ['due', '2030-01-02'],
      ['deadline', ''],
      ['priority', '2'],
      ['recur', ''],
      ['label', 'l1'],
      ['label', 'l2']
    ])
    expect(sent(SAVE)).toEqual([
      { title: 'Buy oat milk', dueDate: '2030-01-02', priority: 2, labelIds: ['l1', 'l2'] }
    ])
    expect(leadsTo(res)).toBe('/today#task-t1')
  })

  it('says why it was not saved, keeping what was filled in', async () => {
    api.failures[SAVE] = 422
    const wrong = await post(path, { title: 'Oat milk', recur: 'sometimes' })
    expect(wrong.status).toBe(400)
    const html = await wrong.text()
    expect(html).toContain('Check what “Repeats” says')
    expect(html).toContain('value="sometimes"')
    expect(await (await post(path, { title: '' })).text()).toContain('Give the task a title.')
  })

  it('is deleted in two steps', async () => {
    expect(await page(path)).toMatch(/<details>.*Delete task….*value="delete".*<\/details>/s)
    const res = await post(path, { intent: 'delete' })
    expect(sent('DELETE /todos/tasks/t1')).toHaveLength(1)
    expect(leadsTo(res)).toBe('/today')
  })

  it('gets, completes, reopens and loses subtasks', async () => {
    const added = await post(path, {
      intent: 'add-subtask',
      title: 'Pay',
      anchor: 'new-subtask'
    })
    expect(leadsTo(added)).toBe(`${path}#new-subtask`)
    expect(sent('POST /todos/tasks/t1/subtasks')).toEqual([{ title: 'Pay' }])

    const step = { subtask: 's1', title: 'Find a bag', anchor: 'subtasks' }
    const changed = await post(path, { ...step, intent: 'complete-subtask' })
    expect(leadsTo(changed)).toBe(`${path}#subtasks`)
    await post(path, { ...step, intent: 'reopen-subtask' })
    expect(sent('PUT /todos/subtasks/s1')).toEqual([
      { title: 'Find a bag', done: true },
      { title: 'Find a bag', done: false }
    ])
    await post(path, { ...step, intent: 'remove-subtask' })
    expect(sent('DELETE /todos/subtasks/s1')).toHaveLength(1)
  })

  it('takes no subtask without a name', async () => {
    await post(path, { intent: 'add-subtask', title: ' ' })
    expect(sent('POST /todos/tasks/t1/subtasks')).toEqual([])
  })
})

describe('projects and labels', () => {
  it('are listed, each with a link and its own form', async () => {
    const html = await page('/lists')
    expect(html).toContain('href="/project/p1"')
    expect(html).toContain('href="/label/l1"')
    expect(html).toContain('aria-label="Edit Home"')
    expect(html).toContain('Its tasks move to the Inbox.')
  })

  it('show how to start without any', async () => {
    api.answers[PROJECTS] = []
    api.answers[LABELS] = []
    const html = await page('/lists')
    expect(html).toContain('No projects yet.')
    expect(html).toContain('No labels yet.')
  })

  it.each([
    ['project', 'projects'],
    ['label', 'labels']
  ])('a %s is added, renamed and deleted', async (kind, all) => {
    const added = await post('/lists', { kind, intent: 'add', name: 'Work' })
    expect(leadsTo(added)).toBe('/lists')
    expect(sent(`POST /todos/${all}`)).toEqual([{ name: 'Work', color: '' }])
    await post('/lists', { kind, intent: 'rename', id: 'x', name: 'Job', color: 'red' })
    expect(sent(`PUT /todos/${all}/x`)).toEqual([{ name: 'Job', color: 'red' }])
    await post('/lists', { kind, intent: 'delete', id: 'x' })
    expect(sent(`DELETE /todos/${all}/x`)).toHaveLength(1)
  })

  it('say what is wrong with a name', async () => {
    const add = (name: string) => post('/lists', { kind: 'label', intent: 'add', name })
    expect(await (await add('')).text()).toContain('Give the label a name.')
    api.failures['POST /todos/labels'] = 409
    const taken = await add('Home')
    expect(taken.status).toBe(400)
    expect(await taken.text()).toContain('There already is a label called “Home”.')
    api.failures['POST /todos/labels'] = 422
    expect(await (await add('x')).text()).toContain('Try a shorter name.')
  })
})

describe('someone else', () => {
  it.each(['/', '/lists', '/new', '/task/t1', '/project/p1'])(
    'without access is told so on %s',
    async (path) => {
      for (const what of Object.keys(api.answers)) api.failures[what] = 403
      const res = await get(path)
      expect(res.status).toBe(403)
      expect(await res.text()).toContain('No access')
    }
  )

  it('finds no task that is not theirs', async () => {
    api.failures[TASK] = 404
    expect((await get('/task/t1')).status).toBe(404)
    api.failures[DONE] = 404
    expect((await post('/', { intent: 'complete', id: 't1' })).status).toBe(404)
  })
})
