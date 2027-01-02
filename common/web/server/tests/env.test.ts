import { pagesOf } from './pages'

let handle: (request: Request) => Promise<Response>

beforeAll(async () => {
  handle = await pagesOf('books')
}, 60_000)

describe('env.js', () => {
  it('serves the bundled kobo-gateway release to the browser uncached', async () => {
    vi.stubEnv('KOBO_GATEWAY_RELEASE', 'abc123')
    try {
      const res = await handle(new Request('http://localhost/env.js'))

      expect(res.status).toBe(200)
      expect(res.headers.get('content-type')).toBe('application/javascript; charset=utf-8')
      expect(res.headers.get('cache-control')).toBe('no-store')
      expect(await res.text()).toBe('window.__ENV__={"KOBO_GATEWAY_RELEASE":"abc123"}')
    } finally {
      vi.unstubAllEnvs()
    }
  })

  it('falls back to dev without a bundled release', async () => {
    vi.stubEnv('KOBO_GATEWAY_RELEASE', '')
    try {
      const res = await handle(new Request('http://localhost/env.js'))

      expect(await res.text()).toBe('window.__ENV__={"KOBO_GATEWAY_RELEASE":"dev"}')
    } finally {
      vi.unstubAllEnvs()
    }
  })
})
