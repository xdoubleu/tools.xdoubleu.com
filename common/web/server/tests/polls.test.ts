import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const poll = {
  id: 'p1',
  title: 'Dinner',
  shareToken: 'tok',
  options: [{ id: 'o1', startsAt: '2030-01-05T18:00:00Z' }],
  votes: [{ id: 'v1', name: 'Sam', answers: [{ optionId: 'o1', answer: 'yes' }] }],
  hideParticipants: false,
  closesAt: '2030-01-01T11:00:00Z',
  closed: false,
  winners: []
}
const summary = {
  id: 'p1',
  title: 'Dinner',
  voteCount: 1,
  createdAt: '2029-12-01T10:00:00Z',
  closed: false
}

const LIST = 'GET /'
const CREATE = 'POST /'
const READ = 'GET /p1'
const DEADLINE = 'PUT /p1/deadline'
const CLOSE = 'PUT /p1/closed'

const session = { Cookie: 'accessToken=old; refreshToken=r1; time_zone=Europe%2FBrussels' }
const get = (path: string) => handle(new Request(site + path, { headers: session }))
const post = (path: string, fields: string[][]) =>
  handle(
    new Request(site + path, {
      method: 'POST',
      body: new URLSearchParams(fields),
      headers: session
    })
  )
const called = (what: string) => api.calls.filter((c) => c.what === what)

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('polls')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [LIST]: [summary],
    [CREATE]: poll,
    [READ]: poll,
    [DEADLINE]: poll,
    [CLOSE]: poll
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

describe('recording how a page is used', () => {
  const signedIn = { headers: { 'x-user-id': 'u1' } }
  const open = async (path: string, init?: RequestInit) =>
    (await handle(new Request(site + path, init))).text()

  beforeEach(() => {
    vi.stubEnv('POSTHOG_KEY', 'phc_test')
    vi.stubEnv('POSTHOG_HOST', 'https://eu.i.posthog.com')
    api.answers['GET /shared/tok'] = poll
  })
  afterEach(() => {
    vi.stubEnv('POSTHOG_KEY', '')
  })

  it('happens for someone who is signed in, on every page with the menu', async () => {
    for (const path of ['/', '/new', '/p1']) {
      const html = await open(path, signedIn)
      expect(html).toMatch(/<script defer="" src="[^"]*array\.full[^"]*"/)
      expect(html).toMatch(/src="\/analytics\.js" data-key="phc_test"[^>]* data-user="u1"/)
    }
  })

  it('never happens for someone without an account', async () => {
    expect(await open('/')).not.toContain('analytics.js')
  })

  it('never happens on the page for voters, not even signed in', async () => {
    const html = await open('/vote/tok', signedIn)
    expect(html).toContain('Dinner')
    expect(html).not.toMatch(/<script[^>]*(?:analytics\.js|array\.full)/)
    expect(html).not.toContain('data-key="phc_test"')
  })

  it('leaves out who voted, and the link that lets anyone vote', async () => {
    const html = await open('/p1', signedIn)
    expect(html).toMatch(/<dd class="ph-no-capture[^"]*">Sam/)
    for (const [tag] of html.matchAll(/<[^>]*\/vote\/tok[^>]*>/g)) {
      expect(tag).toContain('ph-no-capture')
    }
  })
})

describe('hydration', () => {
  it('gives the inline hydration scripts the nonce the page allows', async () => {
    const res = await get('/p1')
    const html = await res.text()
    const policy = res.headers.get('Content-Security-Policy') ?? ''
    const allowed = /script-src 'self' 'nonce-([^']+)'/.exec(policy)?.[1]
    expect(allowed).toBeTruthy()
    const inline = [...html.matchAll(/<script[^>]*\bnonce="([^"]+)"/gi)].map((match) => match[1])
    expect(inline.length).toBeGreaterThan(0)
    for (const nonce of inline) expect(nonce).toBe(allowed)
    expect(html).toMatch(/<script nonce="[^"]+" type="module" async="">/)
  })

  it('answers a HEAD request without a body', async () => {
    const res = await handle(new Request(site + '/p1', { method: 'HEAD', headers: session }))
    expect(res.status).toBe(200)
    expect(await res.text()).toBe('')
  })

  it('waits for all content for a bot, and follows the shell for a browser', async () => {
    const bot = await handle(
      new Request(site + '/p1', {
        headers: { ...session, 'User-Agent': 'Mozilla/5.0 (compatible; Googlebot/2.1)' }
      })
    )
    expect(await bot.text()).toContain('Dinner')
    const browser = await handle(
      new Request(site + '/p1', { headers: { ...session, 'User-Agent': 'Mozilla/5.0' } })
    )
    expect(await browser.text()).toContain('Dinner')
  })
})

describe('the owner', () => {
  it('sees their polls', async () => {
    const html = await (await get('/')).text()
    expect(html).toContain('href="/p1"')
    expect(html).toContain('1 vote · created 01/12/2029')
    expect(called(LIST)[0].headers.cookie).toBe(session.Cookie)
  })

  it('has a menu that shows where they are, and a button to sign out', async () => {
    const res = await get('/')
    const html = await res.text()
    expect(html).toMatch(/<a href="\/" aria-current="page"/)
    expect(html).toContain('href="/new"')
    expect(html).toMatch(/<form[^>]* action="\/sign-out" method="post"/)
    // The browser refuses a form that leads to an address this leaves out.
    expect(res.headers.get('content-security-policy')).toContain("form-action 'self' https://id.")
  })

  it.each(['/', '/vote/tok'])('sees the icon of Polls itself on %s', async (path) => {
    api.answers['GET /shared/tok'] = poll
    const html = await (await get(path)).text()
    // Not the shared address: a browser holds on to the icon it once saw there.
    expect(html).toMatch(/<link rel="icon" href="[^"]*polls\/web\/icon\.svg"/)
    expect(html).toMatch(/<img src="[^"]*polls\/web\/icon\.svg"/)
    expect(html).not.toContain('"/icon.svg"')
  })

  it('sees which polls are open and which are closed', async () => {
    api.answers[LIST] = [summary, { ...summary, id: 'p2', closed: true }]
    const html = await (await get('/')).text()
    expect(html).toContain('>Open</span>')
    expect(html).toContain('>Closed</span>')
  })

  it('is told how to start without polls', async () => {
    api.answers[LIST] = []
    expect(await (await get('/')).text()).toContain('No polls yet')
  })

  it('sees one poll, with its votes, link and deadline', async () => {
    const html = await (await get('/p1')).text()
    expect(html).toContain(`value="${site}/vote/tok"`)
    expect(html).toContain('data-copy-target="share-link"')
    expect(html).toContain('>Copy<')
    expect(html).toContain('Sam')
    expect(html).toContain('value="2030-01-01T12:00"')
    expect(html.match(/<script[^>]*src="[^"]*"[^>]*>/gi)).toEqual([
      '<script src="/theme-init.js">',
      '<script src="/time-zone.js">',
      '<script src="/offline.js" defer="">'
    ])
    expect(html).toMatch(/<script nonce="[^"]+" type="module" async="">/)
  })

  it('sees a poll without votes, and a closed one without its form', async () => {
    api.answers[READ] = { ...poll, votes: [], closed: true }
    const html = await (await get('/p1')).text()
    expect(html).toContain('No votes yet')
    expect(html).toContain('This poll is closed')
    expect(html).not.toContain('name="deadline"')
  })

  it('shares an https link in production, where the proxy ends TLS', async () => {
    vi.stubEnv('NODE_ENV', 'production')
    const html = await (await get('/p1')).text()
    vi.stubEnv('NODE_ENV', 'test')
    expect(html).toContain('value="https://localhost/vote/tok"')
  })

  it('says who gave no answer for a date', async () => {
    api.answers[READ] = { ...poll, votes: [{ id: 'v1', name: 'Sam', answers: [] }] }
    expect(await (await get('/p1')).text()).toMatch(/No answer<\/dt><dd[^>]*>Sam/)
  })

  it('is told so at an address that can be no poll', async () => {
    api.failures['GET /robots.txt'] = 422
    expect((await get('/robots.txt')).status).toBe(404)
  })

  it('gets an error page when the API sends no poll', async () => {
    delete api.answers[READ]
    expect((await get('/p1')).status).toBe(500)
  })

  it('takes a missing deadline for none', async () => {
    await post('/p1', [])
    expect(called(DEADLINE)[0].body).toEqual({})
  })

  it('moves the deadline, removes it, and closes the poll', async () => {
    const moved = await post('/p1', [['deadline', '2030-01-02T12:00']])
    expect(moved.headers.get('location')).toBe('/p1')
    await post('/p1', [['deadline', '']])
    expect(called(DEADLINE).map((c) => c.body)).toEqual([{ closesAt: '2030-01-02T11:00:00Z' }, {}])
    await post('/p1', [
      ['deadline', ''],
      ['intent', 'close']
    ])
    expect(called(CLOSE)).toHaveLength(1)
  })

  it('hears that a deadline was refused', async () => {
    const wrong = await post('/p1', [['deadline', 'soon']])
    expect(wrong.status).toBe(400)
    api.failures[DEADLINE] = 422
    const past = await post('/p1', [['deadline', '2020-01-02T12:00']])
    expect(past.status).toBe(400)
    expect(await past.text()).toContain('must be in the future')
  })
})

describe('a new poll', () => {
  const fields = [
    ['title', 'Dinner'],
    ['date', '2030-01-05T19:00'],
    ['date', ''],
    ['hide-participants', 'on']
  ]

  it('is made from a plain form post', async () => {
    expect(await (await get('/new')).text()).toContain('in the Europe/Brussels time zone')
    const res = await post('/new', fields)
    expect(res.headers.get('location')).toBe('/p1')
    expect(called(CREATE)[0].body).toEqual({
      title: 'Dinner',
      options: ['2030-01-05T18:00:00Z'],
      hideParticipants: true
    })
  })

  it('gets room for more dates, keeping what was filled in', async () => {
    const html = await (await post('/new', [...fields, ['intent', 'more-dates']])).text()
    expect(html.match(/name="date"/g)).toHaveLength(5)
    expect(html).toContain('value="Dinner"')
    expect(html).toContain('value="2030-01-05T19:00"')
    expect(called(CREATE)).toHaveLength(0)
  })

  it('removes a date while the poll is being made, keeping the others', async () => {
    const withThree = [
      ['title', 'Dinner'],
      ['date', '2030-01-05T19:00'],
      ['date', '2030-01-06T19:00'],
      ['date', '2030-01-07T19:00']
    ]
    const html = await (await post('/new', [...withThree, ['intent', 'remove-date:1']])).text()
    expect(html.match(/name="date"/g)).toHaveLength(2)
    expect(html).toContain('value="2030-01-05T19:00"')
    expect(html).toContain('value="2030-01-07T19:00"')
    expect(html).not.toContain('value="2030-01-06T19:00"')
    expect(html).toContain('aria-label="Remove date 1"')
    expect(called(CREATE)).toHaveLength(0)

    const same = await (await post('/new', [...withThree, ['intent', 'remove-date:9']])).text()
    expect(same.match(/name="date"/g)).toHaveLength(3)
  })

  it('says what is wrong, keeping what was filled in', async () => {
    const empty = await post('/new', [['title', 'Dinner']])
    expect(empty.status).toBe(400)
    const html = await empty.text()
    expect(html).toContain('at least one date')
    expect(html).toContain('value="Dinner"')

    api.failures[CREATE] = 422
    expect(await (await post('/new', fields)).text()).toContain('must be in the future')
    api.failures[CREATE] = 500
    expect((await post('/new', fields)).status).toBe(500)
  })
})

describe('someone else', () => {
  it('signs in first, and then comes back', async () => {
    api.failures[READ] = 401
    const res = await get('/p1')
    expect(res.status).toBe(302)
    expect(res.headers.get('location')).toBe('/auth/sign-in?next=%2Fp1')
  })

  it('without access is told so', async () => {
    api.failures[LIST] = 403
    const res = await get('/new')
    expect(res.status).toBe(403)
    expect(await res.text()).toContain('No access')
  })
})

describe('a session the API renews', () => {
  const renewed = ['accessToken=new; Path=/; HttpOnly', 'refreshToken=r2; Path=/; HttpOnly']

  it('reaches the browser, also when the API then refuses', async () => {
    api.setCookies = renewed
    expect((await get('/')).headers.getSetCookie()).toEqual(renewed)
    api.failures[LIST] = 403
    expect((await get('/')).headers.getSetCookie()).toEqual(renewed)
  })

  it('is used for the next call of the same request', async () => {
    api.setCookies = renewed
    api.failures[DEADLINE] = 422
    await post('/p1', [['deadline', '2020-01-02T12:00']])
    expect(called(READ)[0].headers.cookie).toBe(
      'accessToken=new; refreshToken=r2; time_zone=Europe%2FBrussels'
    )
  })
})
