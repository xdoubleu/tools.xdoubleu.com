import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const page = 'http://localhost/vote/abc'
const vote = { id: 'v1', name: 'Sam', answers: [{ optionId: 'o1', answer: 'yes' }] }
const poll = {
  title: 'Dinner',
  options: [{ id: 'o1', startsAt: '2030-01-05T18:00:00Z' }],
  votes: [vote],
  hideParticipants: false,
  tallies: [{ optionId: 'o1', yes: 1, maybe: 0, no: 0 }],
  closed: false,
  winners: []
}

const READ = 'GET /polls/shared/abc'
const VOTE = 'POST /polls/shared/abc/votes'
const CHANGE = 'PUT /polls/shared/abc/votes/v1'

const get = (url: string, headers?: HeadersInit) => handle(new Request(url, { headers }))
const post = (fields: Record<string, string>, headers?: HeadersInit) =>
  handle(new Request(page, { method: 'POST', body: new URLSearchParams(fields), headers }))
const called = (what: string) => api.calls.filter((c) => c.what === what)
const complete = { name: 'Sam', 'answer-o1': 'yes' }

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('polls')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [READ]: poll,
    [VOTE]: { id: 'v1', secret: 's3cret' }
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

/** Votes, and returns the cookie the browser would send back. */
async function votedCookie() {
  const res = await post(complete)
  return res.headers.get('set-cookie')?.split(';')[0] ?? ''
}

/** What a browser hands an offline script. */
type WorkerEvent = { waitUntil: (work: Promise<unknown>) => void }

describe('shared poll page', () => {
  it('sends the whole page as HTML, with no script but the theme and the time zone', async () => {
    const res = await get(page)
    const html = await res.text()
    expect(res.status).toBe(200)
    expect(html).toContain('Dinner')
    expect(html).toContain('5 Jan 2030, 18:00')
    expect(html).toContain('in the UTC time zone')
    expect(html).toContain('<noscript> Turn on JavaScript')
    expect(html.match(/<script[^>]*>/gi)).toEqual([
      '<script src="/theme-init.js">',
      '<script src="/time-zone.js">'
    ])
    expect(res.headers.get('content-security-policy')).toContain("default-src 'self'")
  })

  it.each([
    ['Europe%2FLondon', '5 Jan 2030, 18:00', 'Europe/London'],
    ['Europe%2FBrussels', '5 Jan 2030, 19:00', 'Europe/Brussels'],
    ['Asia%2FTokyo', '6 Jan 2030, 03:00', 'Asia/Tokyo'],
    ['nowhere', '5 Jan 2030, 18:00', 'UTC'],
    ['%E0', '5 Jan 2030, 18:00', 'UTC']
  ])('shows a visitor with time zone %s their own times', async (cookie, time, zone) => {
    const html = await (await get(page, { Cookie: `a=b; time_zone=${cookie}` })).text()
    expect(html).toContain(time)
    expect(html).toContain(`in the ${zone} time zone`)
  })

  it('has no menu: a voter may have no account', async () => {
    const html = await (await get(page)).text()
    expect(html).not.toContain('<nav')
    expect(html).not.toContain('/sign-out')
  })

  it('passes the visitor on to the API', async () => {
    const visitor = {
      'x-forwarded-for': '203.0.113.7',
      'x-user-id': 'u1',
      'x-user-groups': 'polls,books'
    }
    await get(page, visitor)
    expect(api.calls[0].headers).toMatchObject(visitor)
  })

  it('casts a vote from a plain form post, then returns to the page', async () => {
    const res = await post(complete)
    expect(res.status).toBe(302)
    expect(res.headers.get('location')).toBe('/vote/abc?saved')
    const cookie = res.headers.get('set-cookie')
    expect(cookie).toContain('Path=/vote/abc')
    expect(cookie).toContain('HttpOnly')
    expect(called(VOTE)[0].body).toEqual({
      name: 'Sam',
      answers: [{ optionId: 'o1', answer: 'yes' }]
    })
    expect(await (await get(`${page}?saved`)).text()).toContain('Your vote is saved')
  })

  it('fills in and updates the vote of a returning visitor', async () => {
    const headers = { Cookie: await votedCookie() }
    const html = await (await get(page, headers)).text()
    expect(html).toContain('value="Sam"')
    expect(html).toContain('Update vote')
    expect(html.match(/<input[^>]*checked=""[^>]*>/g)).toHaveLength(1)

    api.reset()
    expect((await post(complete, headers)).status).toBe(302)
    expect(called(VOTE)).toHaveLength(0)
    expect(called(CHANGE)[0].body).toMatchObject({ name: 'Sam', secret: 's3cret' })
  })

  it('keeps the vote of someone who comes by the link from before it moved', async () => {
    const cookie = await votedCookie()
    const old = 'http://localhost/polls/vote/abc?saved'
    const res = await get(old, { Cookie: cookie })
    expect(res.status).toBe(307)
    expect(res.headers.get('location')).toBe('/vote/abc?saved')
    const [kept, dropped] = res.headers.getSetCookie()
    expect(kept.split(';')[0]).toBe(cookie)
    expect(kept).toContain('Path=/vote/abc;')
    expect(dropped).toContain('Path=/polls/vote/abc;')
    expect(dropped).toContain('Max-Age=0')
    expect((await get(old)).headers.getSetCookie()).toEqual([])
  })

  it('keeps what was filled in when an answer is missing', async () => {
    const res = await post({ name: 'Alex' })
    const html = await res.text()
    expect(res.status).toBe(400)
    expect(html).toContain('an answer for every option')
    expect(html).toContain('value="Alex"')
    expect(called(VOTE)).toHaveLength(0)
  })

  it('says so when the poll closed in the meantime', async () => {
    api.failures[VOTE] = 409
    const res = await post(complete)
    expect(res.status).toBe(400)
    expect(await res.text()).toContain('closed in the meantime')
  })

  it('says so when a changed vote is refused', async () => {
    const headers = { Cookie: await votedCookie() }
    api.failures[CHANGE] = 409
    expect((await post(complete, headers)).status).toBe(400)
    api.failures[CHANGE] = 403
    expect((await post(complete, headers)).status).toBe(500)
  })

  it('shows a closed poll without the form', async () => {
    api.answers[READ] = { ...poll, closed: true, winners: ['o1'] }
    const html = await (await get(page)).text()
    expect(html).not.toContain('<form')
    expect(html).toContain('Winner')
  })

  it('shows counts only when voters are hidden', async () => {
    api.answers[READ] = { ...poll, votes: [], hideParticipants: true }
    expect(await (await get(page)).text()).toContain('1 yes · 0 maybe · 0 no')
  })

  it('refuses a form posted from another site', async () => {
    const res = await post(complete, { Origin: 'https://evil.example' })
    expect(res.status).toBeGreaterThanOrEqual(400)
    expect(api.calls).toHaveLength(0)
  })

  it('accepts a form from the public address, although TLS ends at the proxy', async () => {
    expect((await post(complete, { Origin: 'https://tools.xdoubleu.com' })).status).toBe(302)
  })

  it('answers an unknown poll with a not-found page, and hides other errors', async () => {
    api.failures[READ] = 404
    const missing = await get(page)
    expect(missing.status).toBe(404)
    expect(await missing.text()).toContain('Page not found')

    api.failures[READ] = 500
    const broken = await get(page)
    expect(broken.status).toBe(500)
    expect(await broken.text()).toContain('Something went wrong')
  })

  it('gets an error page when the API answers without a poll or a vote', async () => {
    delete api.answers[VOTE]
    expect((await post(complete)).status).toBe(500)
    delete api.answers[READ]
    expect((await get(page)).status).toBe(500)
  })

  it('is healthy without the API', async () => {
    expect((await get('http://localhost/healthz')).status).toBe(200)
    expect(api.calls).toHaveLength(0)
  })

  it('clears old offline caches but stays for push, without intercepting fetches', async () => {
    const response = await get('http://localhost/sw.js')
    expect(response.headers.get('content-type')).toBe('text/javascript')
    const script = await response.text()

    const handlers: Record<string, (event: WorkerEvent) => void> = {}
    const removed: string[] = []
    const self = {
      addEventListener: (name: string, handler: (event: WorkerEvent) => void) =>
        (handlers[name] = handler),
      skipWaiting: () => removed.push('waiting'),
      registration: { unregister: () => Promise.resolve(removed.push('script')) },
      clients: { claim: () => Promise.resolve(removed.push('claimed')) }
    }
    const caches = {
      keys: () => Promise.resolve(['a', 'b']),
      delete: (key: string) => Promise.resolve(removed.push(key))
    }
    new Function('self', 'caches', script)(self, caches)
    let done: Promise<unknown> = Promise.resolve()
    const event = { waitUntil: (p: Promise<unknown>) => (done = p) }
    handlers.install(event)
    handlers.activate(event)
    await done
    expect(removed).toEqual(['waiting', 'a', 'b', 'claimed'])
    expect(handlers.push).toBeTypeOf('function')
    expect(handlers.notificationclick).toBeTypeOf('function')
    expect(handlers.fetch).toBeUndefined()
  })
})
