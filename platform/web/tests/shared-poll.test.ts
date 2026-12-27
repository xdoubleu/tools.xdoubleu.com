import { createRequestHandler } from 'react-router'
import { FakeApi } from './fakeApi'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const page = 'http://localhost/polls/vote/abc'
const vote = { id: 'v1', name: 'Sam', answers: [{ optionId: 'o1', answer: 'ANSWER_YES' }] }
const poll = {
  title: 'Dinner',
  options: [{ id: 'o1', startsAt: '2030-01-05T18:00:00Z' }],
  votes: [vote],
  tallies: [{ optionId: 'o1', yes: 1 }]
}

const get = (url: string, headers?: HeadersInit) => handle(new Request(url, { headers }))
const post = (fields: Record<string, string>, headers?: HeadersInit) =>
  handle(new Request(page, { method: 'POST', body: new URLSearchParams(fields), headers }))
const called = (method: string) => api.calls.filter((c) => c.method === method)
const complete = { name: 'Sam', 'answer-o1': '1' }

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = createRequestHandler(await import('virtual:react-router/server-build'), 'production')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    GetSharedPoll: { poll },
    CastVote: { vote, voteSecret: 's3cret' },
    UpdateVote: { vote }
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

/** Votes, and returns the cookie the browser would send back. */
async function votedCookie() {
  const res = await post(complete)
  return res.headers.get('set-cookie')?.split(';')[0] ?? ''
}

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

  it('passes the visitor on to the API', async () => {
    await get(page, { 'X-Forwarded-For': '203.0.113.7' })
    expect(api.calls[0].headers['x-forwarded-for']).toBe('203.0.113.7')
  })

  it('casts a vote from a plain form post, then returns to the page', async () => {
    const res = await post(complete)
    expect(res.status).toBe(302)
    expect(res.headers.get('location')).toBe('/polls/vote/abc?saved')
    const cookie = res.headers.get('set-cookie')
    expect(cookie).toContain('Path=/polls/vote/abc')
    expect(cookie).toContain('HttpOnly')
    expect(called('CastVote')[0].body).toEqual({
      token: 'abc',
      name: 'Sam',
      answers: [{ optionId: 'o1', answer: 'ANSWER_YES' }]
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
    expect(called('CastVote')).toHaveLength(0)
    expect(called('UpdateVote')[0].body).toMatchObject({ voteId: 'v1', voteSecret: 's3cret' })
  })

  it('keeps what was filled in when an answer is missing', async () => {
    const res = await post({ name: 'Alex' })
    const html = await res.text()
    expect(res.status).toBe(400)
    expect(html).toContain('an answer for every option')
    expect(html).toContain('value="Alex"')
    expect(called('CastVote')).toHaveLength(0)
  })

  it('says so when the poll closed in the meantime', async () => {
    api.failures.CastVote = { code: 'failed_precondition' }
    const res = await post(complete)
    expect(res.status).toBe(400)
    expect(await res.text()).toContain('closed in the meantime')
  })

  it('shows a closed poll without the form', async () => {
    api.answers.GetSharedPoll = { poll: { ...poll, closed: true, winnerOptionIds: ['o1'] } }
    const html = await (await get(page)).text()
    expect(html).not.toContain('<form')
    expect(html).toContain('Winner')
  })

  it('shows counts only when voters are hidden', async () => {
    api.answers.GetSharedPoll = { poll: { ...poll, votes: [], hideParticipants: true } }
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
    api.failures.GetSharedPoll = { code: 'not_found' }
    const missing = await get(page)
    expect(missing.status).toBe(404)
    expect(await missing.text()).toContain('Page not found')

    api.failures.GetSharedPoll = { code: 'internal' }
    const broken = await get(page)
    expect(broken.status).toBe(500)
    expect(await broken.text()).toContain('Something went wrong')
  })

  it('gets an error page when the API answers without a poll or a vote', async () => {
    api.answers.CastVote = {}
    expect((await post(complete)).status).toBe(500)
    api.answers.GetSharedPoll = {}
    expect((await get(page)).status).toBe(500)
  })

  it('is healthy without the API', async () => {
    expect((await get('http://localhost/healthz')).status).toBe(200)
    expect(api.calls).toHaveLength(0)
  })
})
