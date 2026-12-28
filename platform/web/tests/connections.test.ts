import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const PERSONAL = 'GET /personal'
const PLATFORM = 'GET /platform'
const SLACK = 'GET /slack'
const slack = {
  setUp: true,
  topics: [{ topic: 'agents', channel: 'C1' }, { topic: 'apps' }],
  channels: [
    { id: 'C1', name: 'agents' },
    { id: 'C2', name: 'noise' }
  ]
}
const todoist = { site: 'todoist', setUp: true, connectedAt: '2030-01-05T18:00:00Z' }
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
  api.answers = { [PERSONAL]: [steam, todoist], [PLATFORM]: [github, sentry], [SLACK]: slack }
})

describe('the page', () => {
  it('shows each service with its state and one button, without a script', async () => {
    const page = await html('/')
    expect(page).toContain('aria-label="Disconnect Todoist"')
    expect(page).toContain('Connected on')
    expect(page).toContain('aria-label="Connect Steam"')
    expect(page).toContain('aria-label="Connect GitHub"')
    expect(page).toContain('It has not been set up yet.')
    expect(page).not.toContain('aria-label="Connect Sentry"')
  })

  it.each([
    ['someone who is no admin', PLATFORM, 'Todoist', 'GitHub'],
    ['an admin without such an app', PERSONAL, 'GitHub', 'Todoist']
  ])('shows %s only their part', async (_who, refused, shown, hidden) => {
    api.failures = { [refused]: 403 }
    const res = await get('/')
    expect(res.status).toBe(200)
    const page = await res.text()
    expect(page).toContain(`Connect ${shown}`.replace('Connect Todoist', 'Disconnect Todoist'))
    expect(page).not.toContain(`onnect ${hidden}`)
  })

  it('is closed to someone with neither, and to nobody in particular', async () => {
    api.failures = { [PERSONAL]: 403, [PLATFORM]: 403, [SLACK]: 403 }
    expect((await get('/')).status).toBe(403)
    api.failures = { [PERSONAL]: 401, [PLATFORM]: 401, [SLACK]: 401 }
    expect((await get('/')).headers.get('location')).toBe('/auth/sign-in?next=%2F')
  })

  it('says so when no app needs anything, and skips a service it does not know', async () => {
    api.answers = { [PERSONAL]: [], [PLATFORM]: [{ site: 'other', setUp: true }], [SLACK]: slack }
    api.failures = { [PLATFORM]: 403 }
    expect(await html('/')).toContain('None of your apps needs')
    api.failures = {}
    expect(await html('/')).not.toContain('aria-label="Connect ')
  })

  it('lets its form lead to the services, and nowhere else', async () => {
    const policy = (await get('/')).headers.get('Content-Security-Policy')
    const forms = policy?.split('; ').find((rule) => rule.startsWith('form-action'))
    expect(forms).toBe(
      "form-action 'self' https://github.com https://sentry.io https://steamcommunity.com https://app.todoist.com https://id.xdoubleu.com"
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
    const res = await get('/callback/todoist?code=c&state=s')
    expect(res.headers.get('location')).toBe('/?connected=todoist')
    expect(api.calls[0]).toMatchObject({
      what: 'PUT /personal/todoist',
      body: { query: 'code=c&state=s' }
    })
  })

  it('says when it did not work, whatever the reason', async () => {
    api.failures = { 'PUT /platform/github': 422 }
    expect((await get('/callback/github?error=x')).headers.get('location')).toBe('/?failed=github')
    expect((await get('/callback/other?code=c')).status).toBe(404)
  })
})

describe('Slack channels', () => {
  const PUT = 'PUT /slack/agents'
  const choose = (topic: string) => post({ intent: 'channel', topic, channel: 'C2' })

  it('shows an admin each type of message with its channel', async () => {
    const page = await html('/')
    expect(page).toContain('aria-label="Channel for Factory and agents"')
    expect(page).toContain('<option value="C1" selected="">#agents</option>')
    expect(page).toContain('<option value="C2">#noise</option>')
    expect(page).not.toContain('not in this list any more')
    api.failures = { [SLACK]: 403 }
    expect(await html('/')).not.toContain('Channel for')
  })

  it('says what is missing', async () => {
    api.answers[SLACK] = { ...slack, channels: [{ id: 'C2', name: 'noise' }] }
    expect(await html('/')).toContain('not in this list any more')
    api.answers[SLACK] = { ...slack, channels: [] }
    expect(await html('/')).toContain('No channels to choose from.')
    api.answers[SLACK] = { setUp: false, topics: [{ topic: 'other' }], channels: [] }
    expect(await html('/')).not.toContain('No channels to choose from.')
    api.answers[SLACK] = { ...slack, topics: [{ topic: 'other' }] }
    expect(await html('/')).not.toContain('Channel for')
  })

  it('saves a choice, and says whether the test message arrived', async () => {
    expect((await choose('agents')).headers.get('location')).toBe('/?channel=saved')
    expect(api.calls[0]).toMatchObject({ what: PUT, body: { channel: 'C2' } })
    api.failures = { [PUT]: 409 }
    expect((await choose('agents')).headers.get('location')).toBe('/?channel=failed')
    api.failures = {}
    expect(await html('/?channel=saved')).toContain('The test message arrived.')
    expect(await html('/?channel=failed')).toContain('did not arrive')
  })

  it('refuses someone who may not, and a type it does not know', async () => {
    api.failures = { [PUT]: 403 }
    expect((await choose('agents')).status).toBe(403)
    expect((await choose('../platform')).status).toBe(404)
  })
})

describe('what Slack sends', () => {
  it('reaches the API as it came, with its signature and nothing about a visitor', async () => {
    const body = '{"type":"url_verification",  "challenge":"abc"}'
    const send = () =>
      handle(
        new Request(`${site}/slack/events`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'X-Slack-Signature': 'v0=1',
            'X-Slack-Request-Timestamp': '17',
            'X-User-Id': 'someone'
          },
          body
        })
      )
    api.answers['POST /slack/events'] = 'abc'
    const res = await send()
    expect(res.status).toBe(200)
    expect(await res.text()).toContain('abc')
    const [{ headers }] = api.calls
    expect(headers['content-length']).toBe(String(body.length))
    expect(headers).toMatchObject({
      'x-slack-signature': 'v0=1',
      'x-slack-request-timestamp': '17'
    })
    expect(headers).not.toHaveProperty('x-user-id')
    api.failures = { 'POST /slack/events': 401 }
    expect((await send()).status).toBe(401)
  })

  it('leaves it to the API to refuse a request without a signature or a body', async () => {
    api.failures = { 'POST /slack/events': 401 }
    const res = await handle(new Request(`${site}/slack/events`, { method: 'POST' }))
    expect(res.status).toBe(401)
    expect(api.calls[0].headers['x-slack-signature']).toBe('')
  })

  it('stops reading what is far too long, and keeps it from the API', async () => {
    let sent = 0
    const endless = new ReadableStream<Uint8Array>({
      pull(controller) {
        sent += 1
        controller.enqueue(new Uint8Array(256 * 1024))
      }
    })
    const init = { method: 'POST', body: endless, duplex: 'half' }
    const res = await handle(new Request(`${site}/slack/events`, init))
    expect(res.status).toBe(413)
    expect(sent).toBeLessThan(10)
    expect(api.calls).toHaveLength(0)
  })
})

describe('disconnecting', () => {
  const DELETE = 'DELETE /personal/todoist'
  const disconnect = () => post({ site: 'todoist', intent: 'disconnect' })

  it('says when the service still lists the permission', async () => {
    api.answers[DELETE] = { cancelled: true }
    expect((await disconnect()).headers.get('location')).toBe('/')
    api.answers[DELETE] = { cancelled: false }
    expect((await disconnect()).headers.get('location')).toBe('/?left=todoist')
  })

  it('is fine with one that is already gone', async () => {
    api.failures = { [DELETE]: 404 }
    expect((await disconnect()).headers.get('location')).toBe('/')
  })
})
