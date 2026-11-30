import posthog from 'posthog-js'
import { clearBreadcrumbs, recordRoute } from '@/lib/report/breadcrumbs'
import { reportContext } from '@/lib/report/context'

vi.mock('posthog-js', () => ({
  default: { __loaded: false, get_session_replay_url: vi.fn(() => 'https://ph/replay/1') }
}))

function setMobile(matches: boolean) {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    value: (query: string) => ({
      ...new EventTarget(),
      matches,
      media: query,
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false
    })
  })
}

beforeEach(() => {
  clearBreadcrumbs()
  setMobile(false)
  posthog.__loaded = false
})

describe('reportContext', () => {
  it('describes the page and device', () => {
    recordRoute('/books')
    setMobile(true)
    const ctx = reportContext('/books/12')
    expect(ctx).toMatchObject({
      app: 'books',
      route: '/books/12',
      trail: ['route /books'],
      replayUrl: '',
      viewport: `${window.innerWidth}x${window.innerHeight}`,
      userAgent: navigator.userAgent,
      mobile: true
    })
  })

  it('leaves the app empty off any app and mobile false on desktop', () => {
    const ctx = reportContext('/nowhere')
    expect(ctx.app).toBe('')
    expect(ctx.mobile).toBe(false)
  })

  it('adds the replay link once PostHog is loaded', () => {
    posthog.__loaded = true
    expect(reportContext('/books').replayUrl).toBe('https://ph/replay/1')
  })
})
