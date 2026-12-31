import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const PERSONAL = 'GET /personal'
const PLATFORM = 'GET /platform'
const steam = { site: 'steam', setUp: true }
const github = { site: 'github', setUp: true }
const sentry = { site: 'sentry', setUp: false }

const get = (path: string) => handle(new Request(site + path))
const html = async (path: string) => (await get(path)).text()
const post = (fields: Record<string, string>) =>
  handle(new Request(site, { method: 'POST', body: new URLSearchParams(fields) }))

beforeAll(async () => {
  process.env.API_URL = await api.start()
  handle = await pagesOf('connections')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = { [PERSONAL]: [steam], [PLATFORM]: [github, sentry] }
})

describe('the page', () => {
  it('shows each service with its state and one button, without a script', async () => {
    const page = await html('/')
    expect(page).toContain('aria-label="Connect Steam"')
    expect(page).toContain('aria-label="Connect GitHub"')
    expect(page).toContain('It has not been set up yet.')
    expect(page).not.toContain('aria-label="Connect Sentry"')
  })

  it('shows a connected service with when it was connected and a disconnect action', async () => {
    api.answers[PERSONAL] = [{ ...steam, connectedAt: '2030-01-05T18:00:00Z' }]
    const page = await html('/')
    expect(page).toContain('Connected on')
    expect(page).toContain('aria-label="Disconnect Steam"')
  })

  it.each([
    ['someone who is no admin', PLATFORM, 'Steam', 'GitHub'],
    ['an admin without such an app', PERSONAL, 'GitHub', 'Steam']
  ])('shows %s only their part', async (_who, refused, shown, hidden) => {
    api.failures = { [refused]: 403 }
    const res = await get('/')
    expect(res.status).toBe(200)
    const page = await res.text()
    expect(page).toContain(`Connect ${shown}`)
    expect(page).not.toContain(`onnect ${hidden}`)
  })

  it('is closed to someone with neither, and to nobody in particular', async () => {
    api.failures = { [PERSONAL]: 403, [PLATFORM]: 403 }
    expect((await get('/')).status).toBe(403)
    api.failures = { [PERSONAL]: 401, [PLATFORM]: 401 }
    expect((await get('/')).headers.get('location')).toBe('/auth/sign-in?next=%2F')
  })

  it('says so when no app needs anything, and skips a service it does not know', async () => {
    api.answers = { [PERSONAL]: [], [PLATFORM]: [{ site: 'other', setUp: true }] }
    api.failures = { [PLATFORM]: 403 }
    expect(await html('/')).toContain('None of your apps needs')
    api.failures = {}
    expect(await html('/')).not.toContain('aria-label="Connect ')
  })

  it('lets its form lead to the services, and nowhere else', async () => {
    const policy = (await get('/')).headers.get('Content-Security-Policy')
    const forms = policy?.split('; ').find((rule) => rule.startsWith('form-action'))
    expect(forms).toBe(
      "form-action 'self' https://github.com https://sentry.io https://steamcommunity.com https://id.xdoubleu.com"
    )
    expect(policy).toContain("default-src 'self'")
  })

  it('tells how the last change went', async () => {
    expect(await html('/?connected=steam')).toContain('Steam is connected.')
    expect(await html('/?failed=steam')).toContain('Steam could not be connected.')
    const left = await html('/?left=sentry')
    expect(left).toContain('href="https://sentry.io/settings/account/authorizations/"')
    expect(await html('/?failed=%3Cb%3E')).not.toContain('could not be connected')
  })
})

describe('connecting', () => {
  it.each([
    ['steam', 'personal'],
    ['github', 'platform']
  ])('leads to %s', async (id, owner) => {
    const url = 'https://elsewhere.example/sign-in?state=s'
    api.answers[`POST /${owner}/${id}/sign-in`] = { url }
    const res = await post({ site: id, intent: 'connect' })
    expect(res.status).toBe(302)
    expect(res.headers.get('location')).toBe(url)
  })

  it('refuses what the API refuses, and what it does not know', async () => {
    api.failures = { 'POST /platform/github/sign-in': 403 }
    expect((await post({ site: 'github', intent: 'connect' })).status).toBe(403)
    expect((await post({ site: '../github', intent: 'connect' })).status).toBe(404)
    expect((await post({ intent: 'connect' })).status).toBe(404)
  })

  it('refuses a form from another site', async () => {
    const res = await handle(
      new Request(site, {
        method: 'POST',
        headers: { Origin: 'https://evil.example', Host: 'localhost' },
        body: new URLSearchParams({ site: 'steam', intent: 'connect' })
      })
    )
    expect(res.status).toBe(400)
    expect(api.calls).toEqual([])
  })

  it('passes on what the service sent along, and takes it out of the address', async () => {
    const res = await get('/callback/steam?code=c&state=s')
    expect(res.headers.get('location')).toBe('/?connected=steam')
    expect(api.calls[0]).toMatchObject({
      what: 'PUT /personal/steam',
      body: { query: 'code=c&state=s' }
    })
  })

  it('says when it did not work, whatever the reason', async () => {
    api.failures = { 'PUT /platform/github': 422 }
    expect((await get('/callback/github?error=x')).headers.get('location')).toBe('/?failed=github')
    expect((await get('/callback/other?code=c')).status).toBe(404)
  })
})

describe('disconnecting', () => {
  const DELETE = 'DELETE /personal/steam'
  const disconnect = () => post({ site: 'steam', intent: 'disconnect' })

  it('says when the service still lists the permission', async () => {
    api.answers[DELETE] = { cancelled: true }
    expect((await disconnect()).headers.get('location')).toBe('/')
    api.answers[DELETE] = { cancelled: false }
    expect((await disconnect()).headers.get('location')).toBe('/?left=steam')
  })

  it('is fine with one that is already gone', async () => {
    api.failures = { [DELETE]: 404 }
    expect((await disconnect()).headers.get('location')).toBe('/')
  })
})
