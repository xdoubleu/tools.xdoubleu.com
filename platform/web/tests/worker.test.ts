type Handler = (event: unknown) => void

interface RequestLike {
  mode: string
}

interface MatchInput {
  request: RequestLike
  url: URL
}

interface FallbackInput {
  request: RequestLike
}

type Matcher = RegExp | ((input: MatchInput) => boolean)

interface RuntimeEntry {
  matcher: Matcher
}

interface FallbackEntry {
  matcher: (input: FallbackInput) => boolean
}

interface Fallbacks {
  entries: FallbackEntry[]
}

interface WorkerConfig {
  precacheEntries: unknown
  runtimeCaching: RuntimeEntry[]
  fallbacks: Fallbacks
}

interface PushedData {
  json?: () => unknown
  text?: () => string
}

interface PushLikeEvent {
  waitUntil: (work: Promise<unknown>) => void
  data?: PushedData
}

interface NotificationData {
  url?: string
}

interface NotificationLike {
  close: () => void
  data?: NotificationData
}

interface NotificationClickLikeEvent {
  notification: NotificationLike
  waitUntil: (work: Promise<unknown>) => void
}

interface MessageData {
  type?: string
}

interface MessageLikeEvent {
  waitUntil: (work: Promise<unknown>) => void
  data: MessageData | null
}

interface Shown {
  title: string
  options: unknown
}

interface LocationLike {
  origin: string
}

interface RegistrationLike {
  showNotification: (title: string, options: unknown) => Promise<void>
}

interface ClientLike {
  focus: () => Promise<void>
}

interface ClientsLike {
  matchAll: () => Promise<ClientLike[]>
  openWindow: (url: string) => Promise<void>
}

interface MockSelf {
  location: LocationLike
  addEventListener: (name: string, handler: Handler) => void
  registration: RegistrationLike
  clients: ClientsLike
}

interface StrategyThis {
  options: unknown
}

interface SerwistThis {
  addEventListeners: () => void
}

const worker = vi.hoisted(() => ({
  handlers: {} as Record<string, Handler>,
  config: undefined as WorkerConfig | undefined
}))

vi.mock('serwist', () => {
  function Strategy(this: StrategyThis, options: unknown) {
    this.options = options
  }
  function Serwist(this: SerwistThis, config: WorkerConfig) {
    worker.config = config
    this.addEventListeners = () => {}
  }
  return {
    Serwist,
    NetworkFirst: Strategy,
    CacheFirst: Strategy,
    ExpirationPlugin: Strategy,
    CacheableResponsePlugin: Strategy
  }
})

const shown: Shown[] = []
const opened: string[] = []
const deleted: string[] = []

const mockSelf: MockSelf = {
  location: { origin: 'https://books.xdoubleu.com' },
  addEventListener: (name: string, handler: Handler) => {
    worker.handlers[name] = handler
  },
  registration: {
    showNotification: (title: string, options: unknown) => {
      shown.push({ title, options })
      return Promise.resolve()
    }
  },
  clients: {
    matchAll: () => Promise.resolve([{ focus: () => Promise.resolve() }]),
    openWindow: (url: string) => {
      opened.push(url)
      return Promise.resolve()
    }
  }
}

beforeAll(async () => {
  vi.stubGlobal('self', mockSelf)
  vi.stubGlobal('caches', {
    keys: () => Promise.resolve(['a', 'b']),
    delete: (key: string) => {
      deleted.push(key)
      return Promise.resolve(true)
    }
  })
  await import('../app/sw')
})

afterAll(() => {
  vi.unstubAllGlobals()
})

function push(data: PushedData | null, work: Promise<unknown>[] = []) {
  const event: PushLikeEvent = {
    waitUntil: (promise) => work.push(promise),
    data: data ?? undefined
  }
  worker.handlers.push!(event)
  return Promise.all(work)
}

function isFunction(value: Matcher): value is (input: MatchInput) => boolean {
  return typeof value === 'function'
}

describe('the offline service worker', () => {
  it('caches navigations and page assets and falls back to the offline page', () => {
    const config = worker.config!
    expect(config.runtimeCaching).toHaveLength(2)
    const navigation = config.runtimeCaching[0]!.matcher
    expect(isFunction(navigation)).toBe(true)
    if (!isFunction(navigation)) return
    const page = (path: string) => ({
      request: { mode: 'navigate' },
      url: new URL(path, 'https://books.xdoubleu.com')
    })
    expect(navigation(page('/e-tombs/read'))).toBe(true)
    expect(navigation(page('/sign-out'))).toBe(false)
    expect(navigation(page('/auth/sign-in'))).toBe(false)
    expect(navigation(page('/healthz'))).toBe(false)
    expect(
      navigation({ request: { mode: 'navigate' }, url: new URL('https://other.example/') })
    ).toBe(false)
    const assets = config.runtimeCaching[1]!.matcher
    expect(assets).toBeInstanceOf(RegExp)
    expect(String(assets)).toContain('page-assets')
    expect(config.fallbacks.entries[0]!.matcher({ request: { mode: 'navigate' } })).toBe(true)
    expect(config.fallbacks.entries[0]!.matcher({ request: { mode: 'cors' } })).toBe(false)
  })

  it('shows notifications from push, with fallbacks for missing or plain text', async () => {
    await push({ json: () => ({ title: 'Hello', body: 'There', url: '/books' }) })
    await push({ json: () => ({ title: 'No body' }) })
    await push(null)
    await push({ json: () => 'not json', text: () => 'Plain' })
    expect(shown).toHaveLength(4)
    expect(shown[0]).toMatchObject({ title: 'Hello', options: { body: 'There' } })
    expect(shown[2]).toMatchObject({ title: 'Notification', options: { body: '' } })
    expect(shown[3]).toMatchObject({ title: 'Notification', options: { body: 'Plain' } })
  })

  it('focuses an open window on notification click, or opens the URL', async () => {
    const work: Promise<unknown>[] = []
    const event: NotificationClickLikeEvent = {
      notification: { close: () => {}, data: { url: '/feed' } },
      waitUntil: (promise) => work.push(promise)
    }
    worker.handlers.notificationclick!(event)
    await Promise.all(work)
    expect(opened).toEqual([])

    const matchAll = mockSelf.clients.matchAll
    mockSelf.clients.matchAll = () => Promise.resolve([])
    const work2: Promise<unknown>[] = []
    const openedEvent: NotificationClickLikeEvent = {
      notification: { close: () => {}, data: undefined },
      waitUntil: (promise) => work2.push(promise)
    }
    worker.handlers.notificationclick!(openedEvent)
    await Promise.all(work2)
    mockSelf.clients.matchAll = matchAll
    expect(opened).toEqual(['/'])
  })

  it('clears every cache on sign-out and ignores other messages', async () => {
    const work: Promise<unknown>[] = []
    const event: MessageLikeEvent = {
      data: { type: 'clear-offline' },
      waitUntil: (promise) => work.push(promise)
    }
    worker.handlers.message!(event)
    await Promise.all(work)
    expect(deleted).toEqual(['a', 'b'])

    deleted.length = 0
    const other: MessageLikeEvent = { data: { type: 'other' }, waitUntil: () => {} }
    const empty: MessageLikeEvent = { data: null, waitUntil: () => {} }
    worker.handlers.message!(other)
    worker.handlers.message!(empty)
    expect(deleted).toEqual([])
  })
})
