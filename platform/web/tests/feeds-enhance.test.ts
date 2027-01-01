import { readFileSync } from 'node:fs'
import { createServer, type Server } from 'node:http'
import path from 'node:path'
import { JSDOM } from 'jsdom'
import { installEnhance } from '../lib/enhance'
import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>
let server: Server
let base = ''

const site = 'http://localhost'
const visitor = {
  Cookie: `time_zone=${encodeURIComponent('Europe/Brussels')}`,
  'X-User-Id': 'u1'
}
const STREAM = 'GET /stream?limit=20&offset=0'
const streamed = {
  id: 'i1',
  feed: 'f1',
  title: 'A first post',
  link: 'https://blog.example/posts/first',
  publishedAt: '2029-12-24T23:30:00Z',
  arrivedAt: '2029-12-25T10:00:00Z',
  bookmarked: false,
  categories: ['Go'],
  source: 'Blog',
  summary: 'How it starts',
  why: 'New from Blog',
  expiresAt: '2029-12-27T17:30:00Z'
}
const bare = { ...streamed, id: 'i2', source: '', summary: '', why: '', expiresAt: undefined }
const list = (...items: unknown[]) => ({ items, more: false })
const request = (url: RequestInfo | URL, init?: RequestInit) => globalThis.fetch(url, init)

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('feeds')
  server = createServer(async (req, res) => {
    let body = ''
    for await (const chunk of req) body += String(chunk)
    const headers = new Headers(visitor)
    if (req.headers['content-type']) headers.set('content-type', req.headers['content-type'])
    const answer = await handle(
      new Request(new URL(req.url ?? '/', site), {
        method: req.method,
        headers,
        body: req.method === 'GET' || req.method === 'HEAD' ? undefined : body
      })
    )
    const headersOut: Record<string, string> = {}
    answer.headers.forEach((value, key) => {
      if (!['set-cookie', 'content-encoding', 'content-length'].includes(key))
        headersOut[key] = value
    })
    res.writeHead(answer.status, headersOut)
    res.end(Buffer.from(await answer.arrayBuffer()))
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const address = server.address()
  if (address === null || typeof address === 'string') throw new Error('no port')
  base = `http://127.0.0.1:${address.port}/`
}, 60_000)

afterAll(() => {
  api.stop()
  server.close()
  vi.unstubAllEnvs()
})

beforeEach(() => {
  api.reset()
  api.answers = {
    [STREAM]: list(streamed, bare),
    'GET /suggestions/rules': [],
    'GET /suggestions/drops': []
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
  vi.spyOn(console, 'warn').mockImplementation(() => undefined)
})

const htmx = readFileSync(
  path.resolve(import.meta.dirname, '../../../node_modules/htmx.org/dist/htmx.min.js'),
  'utf8'
)

async function openEnhanced() {
  const page = await (await request(base)).text()
  const dom = new JSDOM(page, { url: base, runScripts: 'outside-only', pretendToBeVisual: true })
  const { window } = dom
  installEnhance(window.document)
  window.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    const { signal, ...rest } = init ?? {}
    const headers = new Headers(rest.headers)
    let body = rest.body
    if (body instanceof window.URLSearchParams) {
      body = String(body)
      headers.set('content-type', 'application/x-www-form-urlencoded')
    }
    let next = signal
    if (signal) {
      const controller = new AbortController()
      signal.addEventListener('abort', () => controller.abort())
      next = controller.signal
    }
    return request(new URL(url, base), { ...rest, body, headers, signal: next })
  }
  window.eval(htmx)
  window.document.dispatchEvent(new window.Event('DOMContentLoaded', { bubbles: true }))
  const first = window.document.querySelector<HTMLFormElement>('form[hx-post]')
  await waitFor(() => first !== null && processed(first))
  return { dom, window }
}

/** htmx has attached itself to the element and its triggers. */
function processed(element: Element) {
  const live: unknown = Reflect.get(element, '_htmx')
  return (
    typeof live === 'object' && live !== null && 'initialized' in live && live.initialized === true
  )
}

function waitFor(check: () => boolean, ms = 3000) {
  return new Promise<void>((resolve, reject) => {
    const started = Date.now()
    const tick = () => {
      if (check()) return resolve()
      if (Date.now() - started > ms) return reject(new Error('timed out'))
      setTimeout(tick, 10)
    }
    tick()
  })
}

function button(root: ParentNode, value: string) {
  return root.querySelector<HTMLButtonElement>(`button[name="intent"][value="${value}"]`)
}

describe('the enhanced Feeds stream', () => {
  it('sends the htmx attributes and loads the layer, with a plain form underneath', async () => {
    const page = await (await request(base)).text()
    expect(page).toContain('<div id="stream-region">')
    expect(page).toContain('hx-post="/"')
    expect(page).toContain('hx-target="#stream-region"')
    expect(page).toContain('hx-select="#stream-region"')
    expect(page).toContain('hx-swap="outerHTML"')
    expect(page).toContain('<script src="/enhance.js" defer="">')
    expect(page).toContain('method="post"')
  })

  it('dismisses an item and undoes it in place, without reloading the page', async () => {
    const { window } = await openEnhanced()
    const before = window.document.querySelector('#item-i1')
    const form = window.document.querySelector<HTMLFormElement>('#item-i1 form')!
    api.answers[STREAM] = list(bare)
    form.requestSubmit(button(form, 'dismiss'))
    await waitFor(() => window.document.querySelector('#item-i1') === null)
    expect(window.document.querySelector('#item-i1')).toBeNull()
    expect(window.document.body.textContent).toContain('Dismissed')
    expect(window.document.querySelector('#item-i1')).not.toBe(before)
    expect(window.location.pathname).toBe('/')

    const undo = window.document.querySelector<HTMLButtonElement>(
      'form[hx-post] button[value="undismiss"]'
    )!
    const undoForm = undo.form!
    await waitFor(() => processed(undoForm))
    api.answers[STREAM] = list(streamed, bare)
    undoForm.requestSubmit(undo)
    await waitFor(() => window.document.querySelector('#item-i1') !== null)
    expect(window.document.body.textContent).not.toContain('Dismissed')
  })

  it('toggles a bookmark in place, without reloading the page', async () => {
    const { window } = await openEnhanced()
    const form = window.document.querySelector<HTMLFormElement>('#item-i1 form')!
    expect(button(form, 'bookmark')?.getAttribute('aria-label')).toBe('Bookmark')
    api.answers[STREAM] = list({ ...streamed, bookmarked: true }, bare)
    form.requestSubmit(button(form, 'bookmark'))
    await waitFor(
      () =>
        (window.document
          .querySelector('#item-i1 button[name="intent"][value="unbookmark"]')
          ?.getAttribute('aria-label') ?? '') === 'Remove bookmark'
    )
    expect(window.document.querySelector('#item-i1')?.innerHTML).toContain('aria-pressed="true"')
    expect(window.location.pathname).toBe('/')
  })

  it('falls back to a normal form post when the request errors', async () => {
    const { window } = await openEnhanced()
    const form = window.document.querySelector<HTMLFormElement>('#item-i1 form')!
    const nativeSubmit = vi
      .spyOn(window.HTMLFormElement.prototype, 'submit')
      .mockImplementation(() => undefined)
    api.failures['PUT /items/i1/dismissal'] = 500
    form.requestSubmit(button(form, 'dismiss'))
    await waitFor(() => nativeSubmit.mock.calls.length > 0)
    expect(nativeSubmit).toHaveBeenCalledOnce()
    expect(window.document.querySelector('#item-i1')).not.toBeNull()
    const copied = form.querySelector<HTMLInputElement>('[data-enhance-fallback]')
    expect(copied?.name).toBe('intent')
    expect(copied?.value).toBe('dismiss')
  })
})
