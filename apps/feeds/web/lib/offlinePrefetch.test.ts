import { prefetchArticles } from './offlinePrefetch'

interface TestCache {
  match: ReturnType<typeof vi.fn>
  put: ReturnType<typeof vi.fn>
}

interface Setup {
  cache: TestCache
  stored: Map<string, unknown>
  fetch: ReturnType<typeof vi.fn>
  offline: (value: boolean) => void
  cached: (key: string, value?: unknown) => void
}

function setup(online = true, withCaches = true): Setup {
  const stored = new Map<string, unknown>()
  const cache: TestCache = {
    match: vi.fn(async (key: string) => stored.get(key)),
    put: vi.fn(async (key: string, response: unknown) => void stored.set(key, response))
  }
  const fetch = vi.fn(async (url: string) => ({
    ok: true,
    url: `${location.origin}${url}`,
    clone() {
      return this
    }
  }))
  let connected = online
  Object.defineProperty(globalThis.navigator, 'onLine', {
    get: () => connected,
    configurable: true
  })
  vi.stubGlobal('fetch', fetch)
  if (withCaches) vi.stubGlobal('caches', { open: vi.fn(async () => cache) })
  else vi.stubGlobal('caches', undefined)
  return {
    cache,
    stored,
    fetch,
    offline: (value: boolean) => {
      connected = value
    },
    cached: (key: string, value: unknown = { cached: true }) => stored.set(key, value)
  }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('prefetchArticles', () => {
  it('keeps stream articles under their address and the opened link', async () => {
    const page = setup()
    await prefetchArticles(['i1', 'i2'])
    expect(page.fetch.mock.calls.map(([url]) => url).sort()).toEqual(['/i1', '/i2'])
    expect([...page.stored.keys()].sort()).toEqual(['/i1', '/i1?opened', '/i2', '/i2?opened'])
  })

  it('skips an article already kept, and one still cached under only one address', async () => {
    const page = setup()
    page.cached('/i1')
    page.cached('/i1?opened')
    page.cached('/i2')
    await prefetchArticles(['i1', 'i2', 'i3'])
    expect(page.fetch.mock.calls.map(([url]) => url).sort()).toEqual(['/i2', '/i3'])
    expect(page.stored.has('/i2?opened')).toBe(true)
  })

  it('does nothing without a connection, without ids, or without caches', async () => {
    const offline = setup(false)
    await prefetchArticles(['i1'])
    expect(offline.fetch).not.toHaveBeenCalled()
    const second = setup(true, false)
    await prefetchArticles(['i2'])
    expect(second.fetch).not.toHaveBeenCalled()
    const empty = setup()
    await prefetchArticles([])
    expect(empty.fetch).not.toHaveBeenCalled()
  })

  it('skips failed, refused and redirected responses and keeps the rest', async () => {
    const page = setup()
    page.fetch.mockImplementation(async (url: string) => {
      if (url === '/bad') throw new Error('offline')
      if (url === '/refused') return { ok: false, url: `${location.origin}${url}` }
      if (url === '/login') return { ok: true, url: 'https://id.xdoubleu.com/login' }
      return {
        ok: true,
        url: `${location.origin}${url}`,
        clone() {
          return this
        }
      }
    })
    await prefetchArticles(['bad', 'refused', 'login', 'good'])
    expect([...page.stored.keys()].sort()).toEqual(['/good', '/good?opened'])
  })

  it('continues when writing the cache fails, and when cache storage is unavailable', async () => {
    const page = setup()
    page.cache.put.mockRejectedValueOnce(new Error('quota'))
    await prefetchArticles(['i1', 'i2'])
    expect(page.fetch).toHaveBeenCalledTimes(2)
    vi.stubGlobal('caches', {
      open: vi.fn(async () => {
        throw new Error('denied')
      })
    })
    await prefetchArticles(['i3'])
  })

  it('keeps at most 100 articles', async () => {
    const page = setup()
    const many = Array.from({ length: 105 }, (_, i) => `n${i}`)
    await prefetchArticles([...many, 'n1', 'n2'])
    expect(page.fetch).toHaveBeenCalledTimes(100)
  })
})
