import { readFileSync } from 'node:fs'
import path from 'node:path'
import { JSDOM } from 'jsdom'

const script = readFileSync(
  path.resolve(import.meta.dirname, '../../../web/public/feeds-offline.js'),
  'utf8'
)

interface TestCache {
  match: ReturnType<typeof vi.fn>
  put: ReturnType<typeof vi.fn>
}

interface Page {
  dom: JSDOM
  cache: TestCache
  stored: Map<string, unknown>
  fetch: ReturnType<typeof vi.fn>
  offline: (value: boolean) => void
  cached: (key: string, value?: unknown) => void
}

function open(html: string, online = true, withCaches = true): Page {
  const dom = new JSDOM(
    `<ul aria-label="Items">${html}</ul><ul aria-label="Other"><li><a href="/other?opened">Other</a></li></ul>`,
    { url: 'http://localhost/', runScripts: 'outside-only' }
  )
  const stored = new Map<string, unknown>()
  const cache: TestCache = {
    match: vi.fn(async (key: string) => stored.get(key)),
    put: vi.fn(async (key: string, response: unknown) => void stored.set(key, response))
  }
  const fetch = vi.fn(async (url: string) => ({
    ok: true,
    url: `http://localhost${url}`,
    clone() {
      return this
    }
  }))
  let connected = online
  Object.defineProperty(dom.window.navigator, 'onLine', {
    get: () => connected,
    configurable: true
  })
  vi.stubGlobal('fetch', fetch)
  Object.defineProperty(dom.window, 'fetch', { value: fetch, configurable: true })
  if (withCaches) {
    Object.defineProperty(dom.window, 'caches', {
      value: { open: vi.fn(async () => cache) },
      configurable: true
    })
  }
  dom.window.eval(script)
  return {
    dom,
    cache,
    stored,
    fetch,
    offline: (value: boolean) => {
      connected = value
    },
    cached: (key: string, value: unknown = { cached: true }) => stored.set(key, value)
  }
}

const settle = async (expected: () => boolean) => {
  for (let i = 0; i < 50 && !expected(); i++) await new Promise((r) => setTimeout(r, 5))
}

const links = (...ids: string[]) =>
  ids.map((id) => `<li><a href="/${id}?opened">${id}</a></li>`).join('')

describe('feeds-offline.js', () => {
  it('keeps stream articles under their address and the opened link, and skips other links', async () => {
    const page = open(links('i1', 'i2'))
    await settle(() => page.stored.size === 4)
    expect(page.fetch.mock.calls.map(([url]) => url).sort()).toEqual(['/i1', '/i2'])
    expect([...page.stored.keys()].sort()).toEqual(['/i1', '/i1?opened', '/i2', '/i2?opened'])
    expect(page.stored.has('/other?opened')).toBe(false)
  })

  it('skips an article already kept, and one still cached under only one address', async () => {
    const page = open(links('i1', 'i2', 'i3'))
    page.cached('/i1')
    page.cached('/i1?opened')
    page.cached('/i2')
    await settle(() => page.fetch.mock.calls.length === 2 && page.stored.has('/i3?opened'))
    expect(page.fetch.mock.calls.map(([url]) => url).sort()).toEqual(['/i2', '/i3'])
    expect(page.stored.has('/i2?opened')).toBe(true)
  })

  it('does nothing without a connection, without links, or without caches', async () => {
    const offline = open(links('i1'), false)
    const second = open(links('i2'), true, false)
    const empty = open('')
    await new Promise((r) => setTimeout(r, 20))
    expect(offline.fetch).not.toHaveBeenCalled()
    expect(second.fetch).not.toHaveBeenCalled()
    expect(empty.fetch).not.toHaveBeenCalled()
  })

  it('skips failed, refused and redirected responses and keeps the rest', async () => {
    const page = open(links('bad', 'refused', 'login', 'good'))
    page.fetch.mockImplementation(async (url: string) => {
      if (url === '/bad') throw new Error('offline')
      if (url === '/refused') return { ok: false, url: `http://localhost${url}` }
      if (url === '/login') return { ok: true, url: 'https://id.xdoubleu.com/login' }
      return {
        ok: true,
        url: `http://localhost${url}`,
        clone() {
          return this
        }
      }
    })
    await settle(() => page.stored.has('/good?opened'))
    expect([...page.stored.keys()].sort()).toEqual(['/good', '/good?opened'])
  })

  it('continues when writing the cache fails', async () => {
    const page = open(links('i1', 'i2'))
    page.cache.put.mockRejectedValueOnce(new Error('quota'))
    await settle(() => page.stored.has('/i2?opened'))
    expect(page.fetch).toHaveBeenCalledTimes(2)
  })

  it('keeps at most 100 articles and ignores links outside the stream', async () => {
    const many = Array.from({ length: 105 }, (_, i) => `n${i}`)
    const extra =
      '<li><a href="relative?opened">Relative</a></li><li><a href="https://other.example/?opened">Out</a></li>'
    const page = open(links(...many) + extra)
    await settle(() => page.fetch.mock.calls.length === 100)
    expect(page.fetch).toHaveBeenCalledTimes(100)
    expect(page.fetch.mock.calls.some(([url]) => url === 'relative' || url.includes('other'))).toBe(
      false
    )
  })
})
