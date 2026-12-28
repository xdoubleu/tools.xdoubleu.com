import { JSDOM } from 'jsdom'
import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const zone = 'Europe/Brussels'

const summary = {
  id: 'p1',
  title: 'Learn Go',
  goal: 'Write a server',
  paused: false,
  moduleCount: 1,
  itemCount: 2,
  completedItemCount: 1
}
const read = {
  id: 'i1',
  type: 'read',
  description: 'Chapter one',
  completed: false,
  due: ''
}
const check = { ...read, id: 'i2', type: 'checkpoint', description: 'Test', completed: true }
const followed = {
  ...read,
  id: 'i3',
  description: 'The whole book',
  linkedBookId: 'b1',
  linkedBook: { title: 'Go in action', status: 'reading', progressPercent: 40 }
}
const quiz = [{ prompt: 'What?', options: ['this', 'that'], correctAnswerIndex: 1 }]
const stage = { id: 'm1', title: 'Basics', items: [read, check, followed], quiz, quizPassed: false }
const path = {
  id: 'p1',
  title: 'Learn Go',
  goal: 'Write a server',
  routine: 'Daily',
  paused: false,
  reminderSchedules: { read: 'every day' },
  itemCount: 3,
  completedItemCount: 1,
  modules: [stage],
  resources: [
    { text: 'The tour' },
    {
      text: '',
      linkedBookId: 'b1',
      linkedBook: { title: 'Go in action', status: 'to_read', progressPercent: 0 }
    },
    { text: '', linkedFeedItemId: 'f1', linkedFeedItem: { title: 'An article', read: true } }
  ]
}
const reachable = { books: true, feeds: true }
const unreachable = { books: false, feeds: false }
const connected = {
  available: true,
  connected: true,
  needsReconnect: false,
  connectedAt: '2029-12-27T23:30:00Z'
}
const away = { available: false, connected: false, needsReconnect: false }

const LIST = 'GET /learningpaths/paths?offset=0&limit=20'
const PATH = 'GET /learningpaths/paths/p1'
const UPDATE = 'PUT /learningpaths/paths/p1'
const CREATE = 'POST /learningpaths/paths'
const LINKS = 'GET /learningpaths/links'
const TODOIST = 'GET /learningpaths/todoist'
const QUIZ = 'POST /learningpaths/paths/p1/modules/m1/quiz'
const BOOKS = 'GET /learningpaths/books?query='
const FEEDS = 'GET /learningpaths/feed-items?query='
const CONNECT = 'POST /learningpaths/todoist/connection'

const visitor = { Cookie: `time_zone=${encodeURIComponent(zone)}`, 'X-User-Id': 'u1' }
const get = (address: string) => handle(new Request(site + address, { headers: visitor }))
const page = async (address: string) => (await get(address)).text()
type Form = Record<string, string> | [string, string][]
const post = (address: string, form: Form) =>
  handle(
    new Request(site + address, {
      method: 'POST',
      body: new URLSearchParams(form),
      headers: visitor
    })
  )
const posted = async (address: string, form: Form) => (await post(address, form)).text()
const leadsTo = (res: Response) => res.headers.get('location')
const sent = (what: string) => api.calls.filter((c) => c.what === what).map((c) => c.body)

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('learningpaths')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [LIST]: { paths: [summary], hasMore: false },
    [PATH]: path,
    [CREATE]: { id: 'p2' },
    [LINKS]: reachable,
    [TODOIST]: connected,
    [QUIZ]: { correct: [true], percent: 100, passed: true },
    [BOOKS]: [{ id: 'b2', title: 'Another book' }],
    [FEEDS]: [],
    [CONNECT]: { url: 'https://todoist.test/authorize' }
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

describe('the list', () => {
  it('shows each path, and asks as the visitor', async () => {
    const html = await page('/')
    for (const text of ['Learn Go', 'Write a server · 1 module', 'href="/p1"', '1 of 2 done']) {
      expect(html).toContain(text)
    }
    expect(api.calls.find((c) => c.what === LIST)?.headers['x-user-id']).toBe('u1')
  })

  it('goes through the pages', async () => {
    api.answers[LIST] = {
      paths: [{ ...summary, goal: '', moduleCount: 2, itemCount: 0, paused: true }],
      hasMore: true
    }
    const first = await page('/?page=nonsense')
    expect(first).toContain('2 modules')
    expect(first).toContain('Paused')
    expect(first).toContain('href="/?page=2"')
    expect(first).not.toContain('Previous')

    api.answers['GET /learningpaths/paths?offset=20&limit=20'] = { paths: [], hasMore: true }
    const second = await page('/?page=2')
    expect(second).toContain('href="/"')
    expect(second).toContain('href="/?page=3"')
    api.answers['GET /learningpaths/paths?offset=40&limit=20'] = { paths: [], hasMore: false }
    expect(await page('/?page=3')).toContain('href="/?page=2"')
  })

  it('says that there is none yet', async () => {
    api.answers[LIST] = { paths: [], hasMore: false }
    expect(await page('/')).toContain('No learning paths yet.')
  })

  it('was at another address', async () => {
    expect(leadsTo(await get('/list'))).toBe('/')
    expect(leadsTo(await get('/learningpaths/p1'))).toBe('/p1')
  })

  it('sends someone without a session to sign in', async () => {
    api.failures[LIST] = 401
    expect(leadsTo(await get('/'))).toBe('/auth/sign-in?next=%2F')
  })
})

describe('a path', () => {
  it('shows its steps, quiz and resources', async () => {
    const html = await page('/p1')
    for (const text of [
      'Routine: Daily',
      'Mark done: Chapter one',
      'Mark not done: Test',
      'Go in action, 40%',
      'Take quiz (1 question)',
      'The tour',
      'Go in action — to read',
      'An article — read',
      '1/3 items complete',
      'Learning paths” project'
    ]) {
      expect(html).toContain(text)
    }
  })

  it('says what can’t be shown without the other apps', async () => {
    const bare = { ...followed, linkedBook: undefined }
    api.answers[PATH] = {
      ...path,
      goal: '',
      routine: '',
      paused: true,
      itemCount: 0,
      modules: [{ ...stage, items: [bare, { ...read, type: '' }], quizPassed: true }],
      resources: [
        { text: '', linkedBookId: 'b1' },
        { text: '', linkedFeedItemId: 'f1' }
      ]
    }
    api.answers[LINKS] = unreachable
    const html = await page('/p1')
    for (const text of [
      'progress isn’t known here',
      'Books can’t be reached',
      'Feeds can’t be reached',
      'Quiz passed',
      'This path is paused',
      'Resume'
    ]) {
      expect(html).toContain(text)
    }
    api.answers[LINKS] = reachable
    const gone = await page('/p1')
    expect(gone).toContain('The linked book is no longer there')
    expect(gone).toContain('The linked article is no longer there')
    api.answers[PATH] = { ...path, resources: [], modules: [{ ...stage, quiz: [] }] }
    expect(await page('/p1')).not.toContain('Resources')
  })

  it('says where the reminders stand', async () => {
    for (const [todoist, text] of [
      [away, 'Todoist can’t be reached from here yet.'],
      [{ ...connected, connected: false }, 'Connect Todoist'],
      [{ ...connected, needsReconnect: true }, 'Reconnect Todoist']
    ] as const) {
      api.answers[TODOIST] = todoist
      expect(await page('/p1')).toContain(text)
    }
  })

  it('ticks a step and comes back to it', async () => {
    const done = { intent: 'done', id: 'i1', anchor: 'item-i1' }
    expect(leadsTo(await post('/p1', done))).toBe('/p1#item-i1')
    await post('/p1', { ...done, intent: 'undone' })
    expect(sent('PUT /learningpaths/items/i1/completed')).toEqual([
      { completed: true },
      { completed: false }
    ])
  })

  it('pauses, resumes and goes', async () => {
    await post('/p1', { intent: 'pause' })
    await post('/p1', { intent: 'resume' })
    expect(sent('PUT /learningpaths/paths/p1/paused')).toEqual([
      { paused: true },
      { paused: false }
    ])
    expect(leadsTo(await post('/p1', { intent: 'delete' }))).toBe('/')
    expect(sent('DELETE /learningpaths/paths/p1')).toHaveLength(1)
    expect((await post('/p1', { intent: 'other' })).status).toBe(400)
  })

  it('of someone else is not found', async () => {
    api.failures[PATH] = 404
    expect((await get('/p1')).status).toBe(404)
  })
})

/** What a browser sends for the form on a page, without pressing a button. */
function formOn(html: string): [string, string][] {
  const document = new JSDOM(html).window.document
  const form = document.querySelector('main form')
  if (!form) throw new Error('no form')
  const fields = form.querySelectorAll('input, textarea')
  return [...fields].flatMap((field) => {
    const name = field.getAttribute('name')
    if (!name) return []
    const value = field.getAttribute('value') ?? field.textContent ?? ''
    return [[name, value] satisfies [string, string]]
  })
}

const pressed = (form: [string, string][], intent: string): [string, string][] => [
  ...form,
  ['intent', intent]
]
const filled = (form: [string, string][], values: Record<string, string>) =>
  form.map(([name, value]) => [name, values[name] ?? value] satisfies [string, string])

describe('a new path', () => {
  it('saves what was filled in, without the empty rows', async () => {
    const form = formOn(await page('/new'))
    const res = await post(
      '/new',
      filled(form, {
        title: 'Rust',
        'modules.0.title': 'Start',
        'modules.0.items.0.type': 'Do',
        'modules.0.items.0.description': 'Install it'
      })
    )
    expect(leadsTo(res)).toBe('/p2')
    expect(sent(CREATE)).toEqual([
      {
        title: 'Rust',
        goal: '',
        routine: '',
        reminderSchedules: { do: '' },
        modules: [
          {
            title: 'Start',
            items: [{ type: 'Do', description: 'Install it', completed: false }]
          }
        ],
        resources: []
      }
    ])
  })

  it('asks for what is missing', async () => {
    const form = formOn(await page('/new'))
    expect(await posted('/new', form)).toContain('Give the path a title.')
    const untitled = filled(form, { title: 'Rust', 'modules.0.items.0.description': 'x' })
    expect(await posted('/new', untitled)).toContain('Give every module with steps a title.')
    expect(sent(CREATE)).toHaveLength(0)
    api.failures[CREATE] = 422
    const refused = await post('/new', filled(form, { title: 'Rust' }))
    expect(refused.status).toBe(400)
    expect(await refused.text()).toContain('Could not save the path.')
  })

  it('adds and removes rows, keeping what was typed', async () => {
    let form = filled(formOn(await page('/new')), {
      title: 'Rust',
      'modules.0.items.0.type': 'read'
    })
    for (const intent of ['add-module', 'add-item:0', 'add-resource', 'refresh']) {
      form = formOn(await posted('/new', pressed(form, intent)))
    }
    const values = new Map(form)
    expect(values.get('title')).toBe('Rust')
    expect([values.get('modules'), values.get('modules.0.items')]).toEqual(['2', '2'])
    expect(values.get('resources')).toBe('2')
    expect(values.get('schedule.type')).toBe('read')

    for (const intent of ['remove-item:0:0', 'remove-module:1', 'remove-resource:0']) {
      form = formOn(await posted('/new', pressed(form, intent)))
    }
    const left = new Map(form)
    expect([left.get('modules'), left.get('modules.0.items')]).toEqual(['1', '1'])
    expect(left.get('resources')).toBe('1')
    expect((await post('/new', pressed(form, 'nonsense'))).status).toBe(400)
  })

  it('links a book to a step, and unlinks it', async () => {
    let form = formOn(await page('/new'))
    const found = await posted('/new', pressed(form, 'find:book:i-0-0'))
    expect(found).toContain('Another book')
    form = formOn(found)
    const searched = filled(form, { query: 'go' })
    api.answers['GET /learningpaths/books?query=go'] = []
    // Enter in the search field presses the button that saves.
    expect(await posted('/new', searched)).toContain('No book found.')
    expect(await posted('/new', pressed(searched, 'search'))).toContain('No book found.')
    expect(sent(CREATE)).toHaveLength(0)

    const picked = await posted('/new', pressed(form, 'pick:b2'))
    expect(picked).toContain('Unlink step 1 of module 1')
    expect(new Map(formOn(picked)).get('modules.0.items.0.bookId')).toBe('b2')
    const unlinked = await posted('/new', pressed(formOn(picked), 'unlink:i-0-0'))
    expect(new Map(formOn(unlinked)).get('modules.0.items.0.bookId')).toBe('')
  })

  it('links a resource to a feed item or a book', async () => {
    const start = formOn(await page('/new'))
    const none = await posted('/new', pressed(start, 'find:feed:r-0'))
    expect(none).toContain('No feed item found.')
    const closed = await posted('/new', pressed(formOn(none), 'close'))
    expect(closed).not.toContain('No feed item found.')

    api.answers[FEEDS] = [{ id: 'f9', title: 'News' }]
    const found = formOn(await posted('/new', pressed(start, 'find:feed:r-0')))
    const picked = formOn(await posted('/new', pressed(found, 'pick:f9')))
    expect(new Map(picked).get('resources.0.feedId')).toBe('f9')
    await post('/new', filled(picked, { title: 'Rust' }))
    expect(sent(CREATE)).toMatchObject([{ resources: [{ text: '', linkedFeedItemId: 'f9' }] }])

    const books = formOn(await posted('/new', pressed(start, 'find:book:r-0')))
    const book = formOn(await posted('/new', pressed(books, 'pick:b2')))
    await post('/new', filled(book, { title: 'Go' }))
    expect(sent(CREATE)[1]).toMatchObject({ resources: [{ linkedBookId: 'b2' }] })
  })

  it('takes a form that says little', async () => {
    const res = await post('/new', { intent: 'refresh', 'schedule.type': 'read' })
    expect(new Map(formOn(await res.text())).get('modules')).toBe('0')
  })

  it('says that a search failed', async () => {
    api.failures[BOOKS] = 500
    const form = formOn(await page('/new'))
    expect(await posted('/new', pressed(form, 'find:book:i-0-0'))).toContain('The search failed.')
  })

  it('offers no links to apps it can’t reach', async () => {
    api.answers[LINKS] = unreachable
    const html = await page('/new')
    expect(html).toContain('Books and Feeds can’t be reached from here yet')
    expect(html).not.toContain('Link a book')
  })
})

describe('editing a path', () => {
  it('saves everything again, with what can’t be changed here', async () => {
    api.answers[PATH] = {
      ...path,
      modules: [{ ...stage, items: [{ ...check, due: 'friday' }, followed] }]
    }
    const res = await post('/p1/edit', formOn(await page('/p1/edit')))
    expect(leadsTo(res)).toBe('/p1')
    expect(sent(UPDATE)).toEqual([
      {
        title: 'Learn Go',
        goal: 'Write a server',
        routine: 'Daily',
        reminderSchedules: { checkpoint: '', read: 'every day' },
        modules: [
          {
            title: 'Basics',
            quiz,
            items: [
              {
                type: 'checkpoint',
                description: 'Test',
                completed: true,
                due: 'friday'
              },
              {
                type: 'read',
                description: 'The whole book',
                completed: false,
                linkedBookId: 'b1'
              }
            ]
          }
        ],
        resources: [
          { text: 'The tour' },
          { text: '', linkedBookId: 'b1' },
          { text: '', linkedFeedItemId: 'f1' }
        ]
      }
    ])
  })

  it('names links whose app says nothing, and starts an empty path', async () => {
    api.answers[PATH] = {
      ...path,
      modules: [],
      resources: [
        { text: '', linkedBookId: 'b1' },
        { text: '', linkedFeedItemId: 'f1' }
      ]
    }
    const html = await page('/p1/edit')
    expect(html).toContain('A linked book')
    expect(html).toContain('A linked article')
    expect(new Map(formOn(html)).get('modules')).toBe('1')
    api.answers[PATH] = { ...path, modules: [{ ...stage, items: [], quiz: [] }], resources: [] }
    expect(new Map(formOn(await page('/p1/edit'))).get('modules.0.items')).toBe('1')
  })

  it('refuses a form whose quiz is none', async () => {
    const form = formOn(await page('/p1/edit'))
    const res = await post('/p1/edit', filled(form, { 'modules.0.quiz': '{}' }))
    expect(res.status).toBe(400)
  })

  it('keeps the form when it is refused', async () => {
    api.failures[UPDATE] = 422
    const res = await post('/p1/edit', formOn(await page('/p1/edit')))
    expect(res.status).toBe(400)
    expect(await res.text()).toContain('Could not save the path.')
  })
})

describe('a quiz', () => {
  it('asks, grades and leads back', async () => {
    expect(await page('/p1/quiz/m1')).toContain('1. What?')
    const html = await posted('/p1/quiz/m1', { q0: '1' })
    expect(sent(QUIZ)).toEqual([{ answers: [1] }])
    expect(html).toContain('Passed — module complete')
    expect(html).toContain('Correct')
  })

  it('can be taken again after a wrong answer', async () => {
    api.answers[QUIZ] = { correct: [false], percent: 0, passed: false }
    const html = await posted('/p1/quiz/m1', {})
    expect(sent(QUIZ)).toEqual([{ answers: [-1] }])
    expect(html).toContain('Not quite — 0%')
    expect(html).toContain('Retake')
  })

  it('is passed, missing or of another module', async () => {
    api.answers[PATH] = { ...path, modules: [{ ...stage, quizPassed: true }] }
    expect(await page('/p1/quiz/m1')).toContain('Passed — module complete')
    api.answers[PATH] = { ...path, modules: [{ ...stage, quiz: [] }] }
    expect(await page('/p1/quiz/m1')).toContain('This module has no quiz.')
    expect((await get('/p1/quiz/other')).status).toBe(404)
  })
})

describe('the settings', () => {
  it('show the connection on the visitor’s clock, and end it', async () => {
    const html = await page('/settings')
    expect(html).toContain('Connected on 28 Dec 2029, 00:30')
    expect(leadsTo(await post('/settings', { intent: 'disconnect' }))).toBe('/settings')
    expect(sent('DELETE /learningpaths/todoist/connection')).toHaveLength(1)
  })

  it('connect in two steps', async () => {
    api.answers[TODOIST] = { ...connected, connected: false, connectedAt: undefined }
    expect(await page('/settings?todoist_error=1')).toContain('Connecting Todoist failed.')
    const html = await posted('/settings', { intent: 'connect' })
    expect(html).toContain('href="https://todoist.test/authorize"')
  })

  it('ask to connect again', async () => {
    api.answers[TODOIST] = { ...connected, needsReconnect: true }
    expect(await page('/settings')).toContain('Reconnect')
  })

  it('say that Todoist can’t be reached', async () => {
    api.answers[TODOIST] = away
    expect(await page('/settings')).toContain('Todoist can’t be reached from here yet.')
  })
})
