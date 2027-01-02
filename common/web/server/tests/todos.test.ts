import { addDays } from '../../../../apps/todos/web/lib/format'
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
  number: 1,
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
const call = {
  ...milk,
  id: 't2',
  number: 2,
  title: 'Call mum',
  dueDate: today,
  priority: 1,
  subtasks: []
}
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

const TASK = 'GET /tasks/t1'
const SAVE = 'PUT /tasks/t1'
const DONE = 'PUT /tasks/t1/done'
const PROJECTS = 'GET /projects'
const LABELS = 'GET /labels'
const SECTIONS = 'GET /sections?projectId=p1'
const COMMENTS = 'GET /tasks/t1/comments'
const ADD_SECTION = 'POST /sections'
const WEBHOOKS = 'GET /webhooks?projectId=p1'
const ADD_COMMENT = 'POST /tasks/t1/comments'
const ADD = 'POST /quick-add'
const PREVIEW = 'POST /quick-add/preview'
const list = (query: string) => `GET /tasks?${query}&today=${today}`

const projectSections = [
  { id: 's1', name: 'Shopping', projectId: 'p1', position: 0 },
  { id: 's2', name: 'Later', projectId: 'p1', position: 1 }
]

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
    [SECTIONS]: projectSections,
    [WEBHOOKS]: [],
    [COMMENTS]: [],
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
    expect(html).toContain('#1 · Yesterday · Home · @errand · 1/2')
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

  it('has swipe markers, still with plain form buttons', async () => {
    const html = await page('/today')
    expect(html).toContain('data-task-row')
    expect(html).toContain('data-swipe-content="both"')
    expect(html).not.toContain('src="/todos-list.js"')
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
    expect(html).toContain('#2 · Tomorrow · Home')
    expect(html).not.toContain('value="tomorrow"')
  })
})

describe('a project board', () => {
  it('switches between list and board with links, and the board uses the full width', async () => {
    const listHtml = await page('/project/p1')
    expect(listHtml).toContain('href="/project/p1?view=board"')
    expect(listHtml).toContain('href="/project/p1/settings"')
    expect(listHtml).toContain('max-w-3xl')
    const boardHtml = await page('/project/p1?view=board')
    expect(boardHtml).toMatch(/<a href="\/project\/p1" class="[^"]*">List<\/a>/)
    expect(boardHtml).toMatch(
      /<a href="\/project\/p1\?view=board" aria-current="page"[^>]*>Board<\/a>/
    )
    expect(boardHtml).toContain('max-w-none')
    expect(boardHtml).not.toContain('max-w-3xl')
    expect(boardHtml).toContain('sm:flex-1')
    expect(boardHtml).not.toContain('data-quick-add')
  })

  it('groups tasks by section, keeping empty sections and the no-section column', async () => {
    api.answers[list('projectId=p1')] = [
      { ...milk, sectionId: 's2' },
      { ...call, sectionId: undefined }
    ]
    const html = await page('/project/p1?view=board')
    const column = (title: string) => {
      const start = html.indexOf(`aria-label="${title}"`)
      const next = html.indexOf('<section ', start + 1)
      return html.slice(start, next === -1 ? undefined : next)
    }
    expect(column('Shopping')).toContain('Nothing here.')
    expect(column('Shopping')).toContain('aria-label="0 tasks"')
    expect(column('Later')).toContain('Buy milk')
    expect(column('Later')).toContain('aria-label="1 task"')
    expect(column('Later')).not.toContain('Call mum')
    expect(column('No section')).toContain('Call mum')
    expect(html).toContain('aria-label="Add section"')
    expect(html).toContain('Add section')
    expect(html).toContain('href="/task/t1?from=%2Fproject%2Fp1"')
    expect(html).toContain('aria-label="Complete Buy milk"')
    expect(html).toContain('value="section"')
    expect(html).toContain('@errand')
    expect(html).toContain('1/2')
  })

  it('stays on the board after completing or reopening a task', async () => {
    const completed = await post('/project/p1?view=board', {
      intent: 'complete',
      id: 't1',
      anchor: 'task-t1'
    })
    expect(sent(DONE)).toEqual([{ done: true }])
    expect(leadsTo(completed)).toBe('/project/p1?view=board&done=t1#task-t1')

    const reopened = await post('/project/p1?view=board', {
      intent: 'reopen',
      id: 't1',
      anchor: 'task-t1'
    })
    expect(sent(DONE)).toEqual([{ done: true }, { done: false }])
    expect(leadsTo(reopened)).toBe('/project/p1?view=board#task-t1')
  })

  it('moves a task to another section and clears it', async () => {
    const moved = await post('/project/p1?view=board', {
      intent: 'section',
      id: 't1',
      section: 's2',
      anchor: 'task-t1'
    })
    expect(sent(SAVE)).toEqual([{ ...fields, sectionId: 's2' }])
    expect(leadsTo(moved)).toBe('/project/p1?view=board#task-t1')

    api.answers[TASK] = { ...milk, sectionId: 's2' }
    const cleared = await post('/project/p1?view=board', {
      intent: 'section',
      id: 't1',
      section: '',
      anchor: 'task-t1'
    })
    expect(sent(SAVE)[1]).toEqual(fields)
    expect(sent(SAVE)[1]).not.toHaveProperty('sectionId')
    expect(leadsTo(cleared)).toBe('/project/p1?view=board#task-t1')
  })
})

describe('a project’s sections', () => {
  it('are shown as grouped sections in the list with add, rename and delete forms', async () => {
    api.answers[list('projectId=p1')] = [
      { ...milk, sectionId: 's2' },
      { ...call, sectionId: undefined }
    ]
    const html = await page('/project/p1')
    expect(html).toContain('aria-label="Edit Shopping"')
    expect(html).toContain('Delete section…')
    expect(html).toContain('name="projectId" value="p1"')
    expect(html).toContain('Add section')
    const group = (title: string) => {
      const start = html.indexOf(`aria-label="${title}"`)
      const next = html.indexOf('<section ', start + 1)
      return html.slice(start, next === -1 ? undefined : next)
    }
    expect(group('Shopping')).not.toContain('Buy milk')
    expect(group('Later')).toContain('Buy milk')
    expect(group('No section')).toContain('Call mum')
    expect(html).toContain('id="sections"')
  })

  it('are added, renamed and deleted, going back to the same page', async () => {
    const added = await post('/project/p1?view=board', {
      kind: 'section',
      intent: 'add',
      projectId: 'p1',
      name: 'Ideas',
      anchor: 'sections'
    })
    expect(leadsTo(added)).toBe('/project/p1?view=board#sections')
    expect(sent(ADD_SECTION)).toEqual([{ name: 'Ideas', projectId: 'p1' }])

    const renamed = await post('/project/p1', {
      kind: 'section',
      intent: 'rename',
      id: 's1',
      name: 'Food',
      anchor: 'section-s1'
    })
    expect(leadsTo(renamed)).toBe('/project/p1#section-s1')
    expect(sent('PUT /sections/s1')).toEqual([{ name: 'Food' }])

    const deleted = await post('/project/p1?view=board', {
      kind: 'section',
      intent: 'delete',
      id: 's1',
      anchor: 'section-s1'
    })
    expect(leadsTo(deleted)).toBe('/project/p1?view=board#section-s1')
    expect(sent('DELETE /sections/s1')).toHaveLength(1)
  })

  it('say what is wrong with a section name', async () => {
    const add = (name: string) =>
      post('/project/p1', { kind: 'section', intent: 'add', projectId: 'p1', name })
    const empty = await add('')
    expect(empty.status).toBe(400)
    expect(await empty.text()).toContain('Give the section a name.')
    expect(sent(ADD_SECTION)).toEqual([])

    api.failures[ADD_SECTION] = 422
    const long = await add('x')
    expect(long.status).toBe(400)
    expect(await long.text()).toContain('Try a shorter name.')

    api.failures['PUT /sections/s1'] = 422
    const rename = await post('/project/p1', {
      kind: 'section',
      intent: 'rename',
      id: 's1',
      name: 'x'
    })
    expect(rename.status).toBe(400)
    expect(await rename.text()).toContain('Try a shorter name.')
  })
})

describe('a project’s webhooks', () => {
  const hook = { id: 'h1', name: 'Chat', projectId: 'p1', createdAt: '2030-01-02T10:00:00Z' }

  it('are shown in project settings, not on the overview, through Pocket ID', async () => {
    api.answers[WEBHOOKS] = [hook]
    const overview = await page('/project/p1')
    expect(overview).not.toContain('Chat')
    expect(overview).not.toContain('URL shown when created')
    expect(api.calls.some((call) => call.what === WEBHOOKS)).toBe(false)
    api.calls = []
    const html = await page('/project/p1/settings')
    expect(html).toContain('Project settings')
    expect(html).toContain('Chat')
    expect(html).toContain('URL shown when created')
    expect(html).toContain('action="/hooks/connect"')
    expect(html).toContain('name="projectId" value="p1"')
    expect(html).not.toContain('Rotate token')
    expect(html).not.toContain(`${site}/hooks/h1`)
    expect(html).toContain('Delete webhook…')
  })

  it('are fetched only for the settings of a project', async () => {
    await page('/project/p1/settings')
    expect(api.calls.some((call) => call.what === WEBHOOKS)).toBe(true)
    api.calls = []
    await page('/project/p1')
    expect(api.calls.some((call) => call.what.startsWith('GET /webhooks'))).toBe(false)
    await page('/label/l1')
    expect(api.calls.some((call) => call.what.startsWith('GET /webhooks'))).toBe(false)
    expect((await get('/project/other/settings')).status).toBe(404)
  })

  it('send the visitor to Pocket ID to make a hook key', async () => {
    api.answers['POST /webhooks/start'] = {
      url: 'https://id.example/authorize?client_id=todos-hooks'
    }
    const res = await post('/hooks/connect', { projectId: 'p1', name: 'Chat' })
    expect(leadsTo(res)).toBe('https://id.example/authorize?client_id=todos-hooks')
    expect(sent('POST /webhooks/start')).toEqual([{ name: 'Chat', projectId: 'p1' }])
    expect(leadsTo(await get('/hooks/connect'))).toBe('/')
  })

  it('show the full URL once after Pocket ID answers, over https', async () => {
    api.answers['POST /webhooks/finish'] = {
      id: 'h1',
      projectId: 'p1',
      path: '/webhooks/token-1/h1'
    }
    vi.stubEnv('NODE_ENV', 'production')
    const html = await page('/hooks/callback?state=s1&code=c1')
    vi.stubEnv('NODE_ENV', 'test')
    expect(html).toContain('https://localhost/webhooks/token-1/h1')
    expect(html).toContain('id="webhook-url"')
    expect(html).toContain('data-copy-target="webhook-url"')
    expect(html).toContain('ph-no-capture')
    expect(html).toContain('held by Pocket ID')
    expect(html).toContain('href="/project/p1/settings"')
    expect(sent('POST /webhooks/finish')).toEqual([{ state: 's1', code: 'c1' }])
  })

  it('say when a webhook could not be made', async () => {
    api.failures['POST /webhooks/finish'] = 422
    const html = await page('/hooks/callback?state=s1&code=c1')
    expect(html).toContain('That webhook could not be made.')
    expect(html).not.toContain('id="webhook-url"')
    api.calls = []
    expect(await page('/hooks/callback')).toContain('That webhook could not be made.')
    expect(api.calls.length).toBe(0)
  })

  it('pass a verified delivery on to the API with who Pocket ID says it is', async () => {
    api.answers['POST /webhooks/h1'] = {}
    const res = await handle(
      new Request(`${site}/webhooks/h1`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-User-Id': 'u1',
          'X-User-Groups': 'todos',
          'X-Other': 'hidden'
        },
        body: '{"title":"Disk full"}'
      })
    )
    expect(res.status).toBe(200)
    const call = api.calls.find(({ what }) => what === 'POST /webhooks/h1')
    expect(call?.headers['content-type']).toBe('application/json')
    expect(call?.headers['x-user-id']).toBe('u1')
    expect(call?.headers['x-user-groups']).toBe('todos')
    expect(call?.headers['x-other']).toBeUndefined()
    expect(call?.body).toEqual({ title: 'Disk full' })
  })

  it('are renamed and deleted, going back to the same settings page', async () => {
    api.answers['PUT /webhooks/h1'] = hook
    const renamed = await post('/project/p1/settings', {
      kind: 'webhook',
      intent: 'rename',
      id: 'h1',
      name: 'Team chat',
      anchor: 'webhook-h1'
    })
    expect(leadsTo(renamed)).toBe('/project/p1/settings#webhook-h1')
    expect(sent('PUT /webhooks/h1')).toEqual([{ name: 'Team chat' }])

    const deleted = await post('/project/p1/settings', {
      kind: 'webhook',
      intent: 'delete',
      id: 'h1',
      anchor: 'webhook-h1'
    })
    expect(leadsTo(deleted)).toBe('/project/p1/settings#webhook-h1')
    expect(sent('DELETE /webhooks/h1')).toHaveLength(1)
    expect((await post('/project/p1/settings', { kind: 'section' })).status).toBe(400)
  })

  it('say what is wrong with a webhook name', async () => {
    const renamed = await post('/project/p1/settings', {
      kind: 'webhook',
      intent: 'rename',
      id: 'h1',
      name: ' '
    })
    expect(renamed.status).toBe(400)
    expect(await renamed.text()).toContain('Give the webhook a name.')
    expect(sent('PUT /webhooks/h1')).toEqual([])

    api.failures['PUT /webhooks/h1'] = 422
    const long = await post('/project/p1/settings', {
      kind: 'webhook',
      intent: 'rename',
      id: 'h1',
      name: 'x'
    })
    expect(long.status).toBe(400)
    expect(await long.text()).toContain('Try a shorter name.')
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

  it.each(['', 'https://evil.test/new', 'nonsense'])(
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
      'Due 05/01/2030',
      'Deadline 06/01/2030',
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

describe('quick add over a list', () => {
  it('is a plain form over every task list', async () => {
    for (const path of ['/', '/today', '/upcoming', '/project/p1', '/label/l1']) {
      const html = await page(path)
      expect(html).toContain('data-quick-add')
      expect(html).toContain('id="quick-add"')
      expect(html).toContain('name="intent" value="quick-add"')
      expect(html).toContain('name="line"')
    }
  })

  it('adds a task and goes back to the list', async () => {
    const res = await post('/today', { intent: 'quick-add', line: ' Pay rent #home ' })
    expect(sent(ADD)).toEqual([{ text: 'Pay rent #home', today }])
    expect(leadsTo(res)).toBe('/today')
    const board = await post('/project/p1?view=board', { intent: 'quick-add', line: 'x' })
    expect(leadsTo(board)).toBe('/project/p1?view=board')
  })

  it('keeps what was typed and says what is wrong', async () => {
    const empty = await post('/today', { intent: 'quick-add', line: '  ' })
    expect(empty.status).toBe(400)
    const emptyHtml = await empty.text()
    expect(emptyHtml).toContain('Write what needs doing.')
    expect(emptyHtml).toContain('data-quick-add')
    api.failures[ADD] = 422
    const res = await post('/today', { intent: 'quick-add', line: 'p4' })
    expect(res.status).toBe(400)
    expect(await res.text()).toContain('Could not add the task.')
    expect(sent(ADD)).toEqual([{ text: 'p4', today }])
  })

  it('previews a line as it is typed, on the server', async () => {
    api.answers[PREVIEW] = {
      title: 'Pay rent',
      project: 'home',
      labels: ['bills'],
      priority: 4,
      dueDate: '2030-01-05'
    }
    const res = await get('/quick-add/preview?line=Pay%20rent%20%23home')
    expect(res.status).toBe(200)
    expect(res.headers.get('content-type')).toContain('application/json')
    expect(res.headers.get('cache-control')).toBe('no-store')
    expect(await res.json()).toMatchObject({ title: 'Pay rent', project: 'home' })
    expect(sent(PREVIEW)).toEqual([{ text: 'Pay rent #home', today }])

    const blank = await get('/quick-add/preview')
    expect(blank.status).toBe(200)
    expect(sent(PREVIEW).at(-1)).toEqual({ text: '', today })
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
    expect(html).toContain('#1')
    expect(html).toMatch(/<select[^>]*name="section"/)
    expect(html).toMatch(/<option value=""(?: selected="")?>No section<\/option>/)
    expect(html).toContain('<option value="s1">Shopping</option>')
    expect(html).toContain('<option value="s2">Later</option>')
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
    expect(sent('DELETE /tasks/t1')).toHaveLength(1)
    expect(leadsTo(res)).toBe('/today')
  })

  it('gets, completes, reopens and loses subtasks', async () => {
    const added = await post(path, {
      intent: 'add-subtask',
      title: 'Pay',
      anchor: 'new-subtask'
    })
    expect(leadsTo(added)).toBe(`${path}#new-subtask`)
    expect(sent('POST /tasks/t1/subtasks')).toEqual([{ title: 'Pay' }])

    const step = { subtask: 's1', title: 'Find a bag', anchor: 'subtasks' }
    const changed = await post(path, { ...step, intent: 'complete-subtask' })
    expect(leadsTo(changed)).toBe(`${path}#subtasks`)
    await post(path, { ...step, intent: 'reopen-subtask' })
    expect(sent('PUT /subtasks/s1')).toEqual([
      { title: 'Find a bag', done: true },
      { title: 'Find a bag', done: false }
    ])
    await post(path, { ...step, intent: 'remove-subtask' })
    expect(sent('DELETE /subtasks/s1')).toHaveLength(1)
  })

  it('takes no subtask without a name', async () => {
    await post(path, { intent: 'add-subtask', title: ' ' })
    expect(sent('POST /tasks/t1/subtasks')).toEqual([])
  })

  it('saves the chosen section and clears it when none is chosen', async () => {
    const res = await post(path, [
      ['title', 'Buy milk'],
      ['project', 'p1'],
      ['priority', '0'],
      ['section', 's2']
    ])
    expect(sent(SAVE)).toEqual([
      { title: 'Buy milk', projectId: 'p1', priority: 0, labelIds: [], sectionId: 's2' }
    ])
    expect(leadsTo(res)).toBe('/today#task-t1')

    api.answers[TASK] = { ...milk, sectionId: 's2' }
    const selected = await page(path)
    expect(selected).toMatch(/<option value="s2" selected="">Later<\/option>/)
    await post(path, { title: 'Buy milk', project: 'p1', section: '' })
    expect(sent(SAVE)[1]).not.toHaveProperty('sectionId')
  })

  it('does not ask for sections of a task in the Inbox', async () => {
    const inbox = { ...milk, id: 't9', projectId: undefined }
    api.answers['GET /tasks/t9'] = inbox
    api.answers['GET /tasks/t9/comments'] = []
    expect(await page('/task/t9')).toContain('Buy milk')
    expect(api.calls.some((call) => call.what.startsWith('GET /sections'))).toBe(false)
  })
})

describe('comments on a task', () => {
  const path = '/task/t1?from=%2Ftoday'

  it('shows them oldest first, with who wrote them and when', async () => {
    api.answers[COMMENTS] = [
      {
        id: 'c2',
        author: 'agent',
        body: 'Checked the fridge',
        createdAt: '2030-01-02T12:00:00Z'
      },
      { id: 'c1', author: 'u1', body: 'From the store', createdAt: '2030-01-02T10:00:00Z' }
    ]
    const html = await page(path)
    expect(html.indexOf('From the store')).toBeLessThan(html.indexOf('Checked the fridge'))
    expect(html).toContain('>You<')
    expect(html).toContain('>agent<')
    expect(html).toContain('02/01/2030, 11:00')
    expect(html).toContain('02/01/2030, 13:00')
    expect(html).toContain('value="add-comment"')
  })

  it('adds one and goes back to the comments', async () => {
    const res = await post(path, {
      intent: 'add-comment',
      body: ' Call the store ',
      anchor: 'comments'
    })
    expect(sent(ADD_COMMENT)).toEqual([{ body: 'Call the store' }])
    expect(leadsTo(res)).toBe(`${path}#comments`)
  })

  it('refuses an empty one without sending it', async () => {
    const res = await post(path, { intent: 'add-comment', body: '  ', anchor: 'comments' })
    expect(res.status).toBe(400)
    expect(sent(ADD_COMMENT)).toEqual([])
    expect(await res.text()).toContain('Write a comment.')
  })

  it('says when a comment could not be added', async () => {
    api.failures[ADD_COMMENT] = 422
    const res = await post(path, { intent: 'add-comment', body: 'x', anchor: 'comments' })
    expect(res.status).toBe(400)
    expect(await res.text()).toContain('Try a shorter one.')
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

  it('offer no delete for a locked project', async () => {
    api.answers[PROJECTS] = [{ id: 'p1', name: 'Learning paths', color: '', locked: true }]
    const html = await page('/lists')
    expect(html).toContain('href="/project/p1"')
    expect(html).toContain('aria-label="Edit Learning paths"')
    expect(html).not.toContain('Delete project…')
    expect(html).toContain('Delete label…')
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
    expect(sent(`POST /${all}`)).toEqual([{ name: 'Work', color: '' }])
    await post('/lists', { kind, intent: 'rename', id: 'x', name: 'Job', color: 'red' })
    expect(sent(`PUT /${all}/x`)).toEqual([{ name: 'Job', color: 'red' }])
    await post('/lists', { kind, intent: 'delete', id: 'x' })
    expect(sent(`DELETE /${all}/x`)).toHaveLength(1)
  })

  it('say what is wrong with a name', async () => {
    const add = (name: string) => post('/lists', { kind: 'label', intent: 'add', name })
    expect(await (await add('')).text()).toContain('Give the label a name.')
    api.failures['POST /labels'] = 409
    const taken = await add('Home')
    expect(taken.status).toBe(400)
    expect(await taken.text()).toContain('There already is a label called “Home”.')
    api.failures['POST /labels'] = 422
    expect(await (await add('x')).text()).toContain('Try a shorter name.')
  })
})

describe('the Factory board as a normal project', () => {
  const factory = { id: 'p1', name: 'Factory', color: '' }

  it('renders the Factory project with list and board views at the normal project URL', async () => {
    api.answers[PROJECTS] = [factory]
    const html = await page('/project/p1')
    expect(html).toMatch(/<h1[^>]*>Factory<\/h1>/)
    expect(html).toContain('href="/project/p1?view=board"')
    const board = await page('/project/p1?view=board')
    expect(board).toContain('aria-label="Factory board"')
    expect(board).toContain('href="/task/t1?from=%2Fproject%2Fp1"')
    expect(board).toContain('aria-label="Edit Shopping"')
  })

  it('keeps board actions and sections on the normal project board', async () => {
    api.answers[PROJECTS] = [factory]
    const res = await post('/project/p1?view=board', {
      intent: 'complete',
      id: 't1',
      anchor: 'task-t1'
    })
    expect(leadsTo(res)).toBe('/project/p1?view=board&done=t1#task-t1')
    const section = await post('/project/p1?view=board', {
      kind: 'section',
      intent: 'add',
      projectId: 'p1',
      name: 'Ideas',
      anchor: 'sections'
    })
    expect(leadsTo(section)).toBe('/project/p1?view=board#sections')
  })

  it('shows the project once in the normal projects list', async () => {
    api.answers[PROJECTS] = [factory]
    const html = await page('/lists')
    expect(html).toContain('href="/project/p1"')
    expect(html).not.toContain('href="/board"')
    expect(html).not.toContain('Factory board')
  })
})

describe('someone else', () => {
  it.each(['/', '/lists', '/new', '/task/t1', '/project/p1', '/project/p1/settings'])(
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
