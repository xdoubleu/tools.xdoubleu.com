import { existsSync, readFileSync } from 'node:fs'
import { vi } from 'vitest'
import path from 'node:path'
import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>
const site = 'http://feeds.xdoubleu.com'
const visitor: Record<string, string> = {
  'X-User-Id': 'u1',
  'X-User-Groups': 'recipes'
}

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('feeds')
})

afterAll(() => api.stop())
beforeEach(() => api.reset())

const get = (path: string) => handle(new Request(site + path, { headers: visitor }))
const post = (path: string, body: unknown) =>
  handle(
    new Request(site + path, {
      method: 'POST',
      headers: { ...visitor, 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
  )

describe('PWA manifest and push endpoints', () => {
  it('serves an installable manifest for Feeds', async () => {
    const res = await get('/app.webmanifest')
    expect(res.status).toBe(200)
    expect(res.headers.get('content-type')).toBe('application/manifest+json')
    const text = await res.text()
    expect(text).toContain('"name":"Feeds"')
    expect(text).toContain('"short_name":"Feeds"')
    expect(text).toContain('"display":"standalone"')
    expect(text).toContain('/icons/feeds-192.png')
    expect(text).toContain('/icons/feeds-apple.png')
  })

  it('does not let a static public manifest shadow the per-app manifest', () => {
    const publicDir = path.resolve(import.meta.dirname, '../../../web/public')
    expect(existsSync(path.join(publicDir, 'app.webmanifest'))).toBe(false)
  })

  it('puts the home screen and manifest tags on every page', async () => {
    api.answers['GET /feeds/settings'] = { dailyEmail: true, problemEmail: true }
    api.answers['GET /feeds/rules'] = []
    api.answers['GET /feeds/suggestions/rules'] = []
    api.answers['GET /feeds/subscriptions'] = []
    const html = await (await get('/settings')).text()
    expect(html).toContain('rel="manifest" href="/app.webmanifest"')
    expect(html).toMatch(
      /rel="apple-touch-icon" sizes="180x180" href="\/icons\/feeds-apple\.png\?v=[0-9a-f]+"/
    )
    expect(html).toContain('name="apple-mobile-web-app-title" content="Feeds"')
    expect(html).toContain('name="application-name" content="Feeds"')
    expect(html).toContain('name="apple-mobile-web-app-capable"')
  })

  it('adds the notifications opt-in on Feeds pages', async () => {
    api.answers['GET /feeds/settings'] = { dailyEmail: true, problemEmail: true }
    api.answers['GET /feeds/rules'] = []
    api.answers['GET /feeds/suggestions/rules'] = []
    api.answers['GET /feeds/subscriptions'] = []
    const html = await (await get('/settings')).text()
    expect(html).toContain('data-push')
    expect(html).toContain('/push.js')
  })

  it('reads the push config from the API', async () => {
    api.answers['GET /push/config'] = { enabled: true, publicKey: 'pub' }
    const res = await get('/push/config')
    expect(res.status).toBe(200)
    expect(await res.json()).toEqual({ enabled: true, publicKey: 'pub' })
    expect(api.calls[0]).toMatchObject({
      what: 'GET /push/config',
      headers: expect.objectContaining({ 'x-user-id': 'u1' })
    })
  })

  it('forwards a subscription with its keys', async () => {
    const res = await post('/push/subscriptions', {
      endpoint: 'https://push.example/a',
      keys: { p256dh: 'key', auth: 'auth' }
    })
    expect(res.status).toBe(204)
    expect(api.calls[0]).toMatchObject({
      what: 'POST /push/subscriptions',
      body: { endpoint: 'https://push.example/a', p256dh: 'key', auth: 'auth' }
    })
  })

  it('forwards unsubscribe and test', async () => {
    expect((await post('/push/unsubscribe', { endpoint: 'https://push.example/a' })).status).toBe(
      204
    )
    expect(api.calls[0]).toMatchObject({
      what: 'POST /push/unsubscribe',
      body: { endpoint: 'https://push.example/a' }
    })
    api.answers['POST /push/test'] = { sent: 1 }
    const res = await post('/push/test', {})
    expect(res.status).toBe(200)
    expect(await res.json()).toEqual({ sent: 1 })
  })

  it('refuses a malformed body and an unknown push path', async () => {
    const bad = await handle(
      new Request(site + '/push/subscriptions', {
        method: 'POST',
        headers: { ...visitor, 'Content-Type': 'application/json' },
        body: 'not json'
      })
    )
    expect(bad.status).toBe(400)
    expect((await post('/push/other', {})).status).toBe(404)
    expect(api.calls).toHaveLength(0)
  })

  it('keeps the push script testable: subscribe, test and unsubscribe', async () => {
    const script = readFileSync(
      path.resolve(import.meta.dirname, '../../../web/public/push.js'),
      'utf8'
    )
    expect(script).toContain('/sw.js')
    expect(script).toContain('applicationServerKey')
  })
})
