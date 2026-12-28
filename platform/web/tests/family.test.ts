import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const alone = { members: [{ id: 'me', you: true }], sent: [], received: [], canBeInvited: true }
const together = { ...alone, members: [{ id: 'other', you: false }, ...alone.members] }
const invited = { ...alone, received: [{ id: 'i1', fromId: 'inviter' }] }

const FAMILY = 'GET /family'
const INVITE = 'POST /invites'
const JOIN = 'PUT /received/i1/accepted'
const DECLINE = 'DELETE /received/i1'
const WITHDRAW = 'DELETE /invites/i2'
const LEAVE = 'DELETE /family/me'

// What the gateway says about the visitor.
const headers = { 'x-user-id': 'me', 'x-user-groups': 'food', 'x-user-email': 'me@example.com' }
const get = (path: string) => handle(new Request(site + path, { headers }))
const read = async (path: string) => (await get(path)).text()
const post = (path: string, fields: Record<string, string> = {}) =>
  handle(new Request(site + path, { method: 'POST', body: new URLSearchParams(fields), headers }))
const called = (what: string) => api.calls.filter((c) => c.what === what)
const pictureOf = (id: string) =>
  `src="https://id.xdoubleu.com/api/users/${id}/profile-picture.png"`

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('family')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = { [FAMILY]: alone }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

describe('the home page', () => {
  it('shows the family by picture, and has inviting in the bar', async () => {
    api.answers[FAMILY] = together
    const res = await get('/')
    const html = await res.text()
    expect(html).toContain(pictureOf('me'))
    expect(html).toContain(pictureOf('other'))
    expect(html).toContain('href="/leave"')
    expect(html).toContain('href="/invite"')
    // The browser shows no picture from an address this leaves out.
    expect(res.headers.get('content-security-policy')).toMatch(/img-src [^;]*https:/)
  })

  it('tells the API who the gateway says it is', async () => {
    await get('/')
    expect(called(FAMILY)[0].headers).toMatchObject(headers)
  })

  it('has nothing to leave for someone alone', async () => {
    const html = await read('/')
    expect(html).toContain('It is just you')
    expect(html).not.toContain('href="/leave"')
  })

  it('leads to an invite, and says when none can arrive', async () => {
    api.answers[FAMILY] = invited
    const html = await read('/')
    expect(html).toContain('href="/received/i1"')
    expect(html).toContain(pictureOf('inviter'))
    expect(html).not.toContain('Confirm your email')
    api.answers[FAMILY] = { ...alone, canBeInvited: false }
    const page = await read('/')
    expect(page).toContain('Confirm your email')
    expect(page).toContain('href="https://id.xdoubleu.com/settings/account"')
  })

  it('takes back an invite, also one that is gone already', async () => {
    api.answers[FAMILY] = { ...alone, sent: [{ id: 'i2', email: 'x@example.com' }] }
    expect(await read('/')).toMatch(/ph-no-capture[^>]*>x@example\.com/)
    for (const failure of [undefined, 404]) {
      api.failures[WITHDRAW] = failure
      const res = await post('/', { withdraw: 'i2' })
      expect(res.headers.get('location')).toBe('/')
    }
    expect(called(WITHDRAW)).toHaveLength(2)
    api.failures[WITHDRAW] = 500
    expect((await post('/', { withdraw: 'i2' })).status).toBe(500)
  })
})

describe('inviting', () => {
  it('sends the address and goes home', async () => {
    expect(await read('/invite')).toMatch(/<input[^>]*type="email"/)
    const res = await post('/invite', { email: 'x@example.com' })
    expect(res.headers.get('location')).toBe('/')
    expect(called(INVITE)[0].body).toEqual({ email: 'x@example.com' })
  })

  it.each([
    [422, 'someone else'],
    [409, 'too many open invites']
  ])('keeps what was typed when refused with %i', async (status, message) => {
    api.failures[INVITE] = status
    const res = await post('/invite', { email: 'me@example.com' })
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain(message)
    expect(html).toContain('value="me@example.com"')
  })
})

describe('an invite', () => {
  it('says what joining means before anything changes', async () => {
    api.answers[FAMILY] = invited
    const html = await read('/received/i1')
    expect(html).toContain(pictureOf('inviter'))
    expect(html).toContain('also what they made before today')
    expect(html).not.toContain('You leave the family you are in now')
    api.answers[FAMILY] = { ...together, received: invited.received }
    expect(await read('/received/i1')).toContain('You leave the family you are in now')
    expect(api.calls.every(({ what }) => what === FAMILY)).toBe(true)
  })

  it.each([
    ['join', JOIN],
    ['decline', DECLINE],
    // Joining takes the button that says so.
    ['', DECLINE]
  ])('is answered with “%s”', async (intent, call) => {
    const res = await post('/received/i1', { intent })
    expect(res.headers.get('location')).toBe('/')
    expect(api.calls.map(({ what }) => what)).toEqual([call])
  })

  it('that is not theirs does not exist', async () => {
    expect((await get('/received/i1')).status).toBe(404)
    api.failures[JOIN] = 404
    expect((await post('/received/i1', { intent: 'join' })).status).toBe(404)
  })
})

describe('leaving', () => {
  it('says what it means, then leaves', async () => {
    api.answers[FAMILY] = together
    expect(await read('/leave')).toContain('It all stays with the others')
    expect(called(LEAVE)).toHaveLength(0)
    expect((await post('/leave')).headers.get('location')).toBe('/')
    expect(called(LEAVE)).toHaveLength(1)
  })

  it('is not offered to someone alone', async () => {
    expect((await get('/leave')).headers.get('location')).toBe('/')
  })
})

it.each(['/', '/invite', '/received/i1', '/leave'])('refuses %s without access', async (path) => {
  api.failures[FAMILY] = 403
  const res = await get(path)
  expect(res.status).toBe(403)
  expect(await res.text()).toContain('No access')
})

it('refuses a form from another site', async () => {
  const res = await handle(
    new Request(`${site}/leave`, {
      method: 'POST',
      body: new URLSearchParams(),
      headers: { ...headers, Origin: 'https://evil.example' }
    })
  )
  expect(res.status).toBe(400)
  expect(called(LEAVE)).toHaveLength(0)
})
