import { readFileSync } from 'node:fs'
import path from 'node:path'
import { JSDOM } from 'jsdom'

const script = readFileSync(
  path.resolve(import.meta.dirname, '../../../web/public/offline.js'),
  'utf8'
)

interface Options {
  controller?: boolean
  readyActive?: boolean
}

type Loaded = {
  dom: JSDOM
  register: ReturnType<typeof vi.fn>
  posted: unknown[]
  online: (value: boolean) => void
  banner: HTMLElement
}

function open(options: Options = {}): Loaded {
  const dom = new JSDOM(
    '<p data-offline-banner hidden>Offline</p><form action="/sign-out" method="post"></form>',
    {
      url: 'http://localhost/',
      runScripts: 'outside-only'
    }
  )
  const { window } = dom
  const posted: unknown[] = []
  const register = vi.fn(() => Promise.resolve())
  const active = { postMessage: (message: unknown) => posted.push(message) }
  const controller = options.controller === false ? null : active
  const serviceWorker = {
    register,
    controller,
    ready: Promise.resolve({ active: options.readyActive === false ? null : active })
  }
  Object.defineProperty(window.navigator, 'serviceWorker', {
    value: serviceWorker,
    configurable: true
  })
  let online = true
  Object.defineProperty(window.navigator, 'onLine', {
    get: () => online,
    configurable: true
  })
  window.eval(script)
  return {
    dom,
    register,
    posted,
    online: (value: boolean) => {
      online = value
      window.dispatchEvent(new window.Event(value ? 'online' : 'offline'))
    },
    banner: window.document.querySelector<HTMLElement>('[data-offline-banner]')!
  }
}

const flush = () => new Promise((resolve) => setTimeout(resolve, 0))

describe('offline.js', () => {
  it('registers the worker from every page and ignores a refused registration', async () => {
    const { register } = open()
    expect(register).toHaveBeenCalledWith('/sw.js', { updateViaCache: 'none' })
    const failing = new JSDOM('', { url: 'http://localhost/', runScripts: 'outside-only' })
    const refused = vi.fn(() => Promise.reject(new Error('no')))
    Object.defineProperty(failing.window.navigator, 'serviceWorker', {
      value: { register: refused },
      configurable: true
    })
    expect(() => failing.window.eval(script)).not.toThrow()
    await flush()
  })

  it('shows the banner only while offline', () => {
    const { banner, online } = open()
    expect(banner.hidden).toBe(true)
    online(false)
    expect(banner.hidden).toBe(false)
    online(true)
    expect(banner.hidden).toBe(true)
  })

  it('clears offline data on sign-out and tells the worker', async () => {
    const { dom, posted, banner } = open()
    const storage = dom.window.localStorage
    storage.setItem('offline:book:b1', 'kept')
    storage.setItem('books:reader-theme', 'dark')
    const form = dom.window.document.querySelector('form')!
    form.dispatchEvent(new dom.window.Event('submit', { bubbles: true, cancelable: true }))
    expect(storage.getItem('offline:book:b1')).toBeNull()
    expect(storage.getItem('books:reader-theme')).toBe('dark')
    expect(posted).toEqual([{ type: 'clear-offline' }])
    expect(banner).toBeDefined()
  })

  it('ignores other forms and reaches the active worker when none controls the page', async () => {
    const { dom, posted } = open({ controller: false })
    const other = dom.window.document.createElement('form')
    other.setAttribute('action', '/other')
    dom.window.document.body.append(other)
    other.dispatchEvent(new dom.window.Event('submit', { bubbles: true, cancelable: true }))
    await flush()
    expect(posted).toEqual([])
    const signOut = dom.window.document.querySelector('form')!
    signOut.dispatchEvent(new dom.window.Event('submit', { bubbles: true, cancelable: true }))
    await flush()
    expect(posted).toEqual([{ type: 'clear-offline' }])
  })

  it('does nothing when the worker is unavailable', () => {
    const dom = new JSDOM('<p data-offline-banner hidden>Offline</p>', {
      url: 'http://localhost/',
      runScripts: 'outside-only'
    })
    Object.defineProperty(dom.window.navigator, 'serviceWorker', {
      value: undefined,
      configurable: true
    })
    expect(() => dom.window.eval(script)).not.toThrow()
  })
})
