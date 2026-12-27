import { createRequestHandler } from 'react-router'
import { FakeApi } from './fakeApi'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const poll = {
  id: 'p1',
  title: 'Dinner',
  shareToken: 'tok',
  options: [{ id: 'o1', startsAt: '2030-01-05T18:00:00Z' }],
  votes: [{ id: 'v1', name: 'Sam', answers: [{ optionId: 'o1', answer: 'ANSWER_YES' }] }],
  voteCount: 1,
  createdAt: '2029-12-01T10:00:00Z',
  closesAt: '2030-01-01T11:00:00Z'
}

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
const called = (method: string) => api.calls.filter((c) => c.method === method)

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = createRequestHandler(await import('virtual:react-router/server-build'), 'production')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    ListPolls: { polls: [poll] },
    GetPoll: { poll },
    CreatePoll: { poll },
    SetDeadline: { poll },
    ClosePoll: { poll }
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

describe('the owner', () => {
  it('sees their polls', async () => {
    const html = await (await get('/polls')).text()
    expect(html).toContain('href="/polls/p1"')
    expect(html).toContain('1 vote · created 1 Dec 2029')
    expect(called('ListPolls')[0].headers.cookie).toBe(session.Cookie)
  })

  it('is told how to start without polls', async () => {
    api.answers.ListPolls = {}
    expect(await (await get('/polls')).text()).toContain('No polls yet')
  })

  it('sees one poll, with its votes, link and deadline', async () => {
    const html = await (await get('/polls/p1')).text()
    expect(html).toContain(`value="${site}/polls/vote/tok"`)
    expect(html).toContain('Sam')
    expect(html).toContain('value="2030-01-01T12:00"')
    expect(html.match(/<script[^>]*>/gi)).toEqual([
      '<script src="/theme-init.js">',
      '<script src="/time-zone.js">'
    ])
  })

  it('sees a poll without votes, and a closed one without its form', async () => {
    api.answers.GetPoll = { poll: { ...poll, votes: [], closed: true } }
    const html = await (await get('/polls/p1')).text()
    expect(html).toContain('No votes yet')
    expect(html).toContain('This poll is closed')
    expect(html).not.toContain('<form')
  })

  it('shares an https link in production, where the proxy ends TLS', async () => {
    vi.stubEnv('NODE_ENV', 'production')
    const html = await (await get('/polls/p1')).text()
    vi.stubEnv('NODE_ENV', 'test')
    expect(html).toContain('value="https://localhost/polls/vote/tok"')
  })

  it('gets an error page when the API sends no poll', async () => {
    api.answers.GetPoll = {}
    expect((await get('/polls/p1')).status).toBe(500)
  })

  it('takes a missing deadline for none', async () => {
    await post('/polls/p1', [])
    expect(called('SetDeadline')[0].body).toEqual({ id: 'p1' })
  })

  it('moves the deadline, removes it, and closes the poll', async () => {
    const moved = await post('/polls/p1', [['deadline', '2030-01-02T12:00']])
    expect(moved.headers.get('location')).toBe('/polls/p1')
    await post('/polls/p1', [['deadline', '']])
    expect(called('SetDeadline').map((c) => c.body)).toEqual([
      { id: 'p1', closesAt: '2030-01-02T11:00:00Z' },
      { id: 'p1' }
    ])
    await post('/polls/p1', [
      ['deadline', ''],
      ['intent', 'close']
    ])
    expect(called('ClosePoll')[0].body).toEqual({ id: 'p1' })
  })

  it('hears that a deadline was refused', async () => {
    const wrong = await post('/polls/p1', [['deadline', 'soon']])
    expect(wrong.status).toBe(400)
    api.failures.SetDeadline = { code: 'invalid_argument' }
    const past = await post('/polls/p1', [['deadline', '2020-01-02T12:00']])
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
    expect(await (await get('/polls/new')).text()).toContain('in the Europe/Brussels time zone')
    const res = await post('/polls/new', fields)
    expect(res.headers.get('location')).toBe('/polls/p1')
    expect(called('CreatePoll')[0].body).toEqual({
      title: 'Dinner',
      optionStartsAt: ['2030-01-05T18:00:00Z'],
      hideParticipants: true
    })
  })

  it('gets room for more dates, keeping what was filled in', async () => {
    const html = await (await post('/polls/new', [...fields, ['intent', 'more-dates']])).text()
    expect(html.match(/name="date"/g)).toHaveLength(5)
    expect(html).toContain('value="Dinner"')
    expect(html).toContain('value="2030-01-05T19:00"')
    expect(called('CreatePoll')).toHaveLength(0)
  })

  it('says what is wrong, keeping what was filled in', async () => {
    const empty = await post('/polls/new', [['title', 'Dinner']])
    expect(empty.status).toBe(400)
    const html = await empty.text()
    expect(html).toContain('at least one date')
    expect(html).toContain('value="Dinner"')

    api.failures.CreatePoll = { code: 'invalid_argument' }
    expect(await (await post('/polls/new', fields)).text()).toContain('must be in the future')
    api.failures.CreatePoll = { code: 'internal' }
    expect((await post('/polls/new', fields)).status).toBe(500)
  })
})

describe('someone else', () => {
  it('signs in first, and then comes back', async () => {
    api.failures.GetPoll = { code: 'unauthenticated' }
    const res = await get('/polls/p1')
    expect(res.status).toBe(302)
    expect(res.headers.get('location')).toBe('/auth/sign-in?next=%2Fpolls%2Fp1')
  })

  it('without access is told so', async () => {
    api.failures.ListPolls = { code: 'permission_denied' }
    const res = await get('/polls/new')
    expect(res.status).toBe(403)
    expect(await res.text()).toContain('No access')
  })
})

describe('a session the API renews', () => {
  const renewed = ['accessToken=new; Path=/; HttpOnly', 'refreshToken=r2; Path=/; HttpOnly']

  it('reaches the browser, also when the API then refuses', async () => {
    api.setCookies = renewed
    expect((await get('/polls')).headers.getSetCookie()).toEqual(renewed)
    api.failures.ListPolls = { code: 'permission_denied' }
    expect((await get('/polls')).headers.getSetCookie()).toEqual(renewed)
  })

  it('is used for the next call of the same request', async () => {
    api.setCookies = renewed
    api.failures.SetDeadline = { code: 'invalid_argument' }
    await post('/polls/p1', [['deadline', '2020-01-02T12:00']])
    expect(called('GetPoll')[0].headers.cookie).toBe(
      'accessToken=new; refreshToken=r2; time_zone=Europe%2FBrussels'
    )
  })
})
