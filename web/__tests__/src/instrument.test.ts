const { mockSentryInit, mockPostHogInit } = vi.hoisted(() => ({
  mockSentryInit: vi.fn(),
  mockPostHogInit: vi.fn()
}))

vi.mock('@sentry/react', () => ({ init: mockSentryInit }))

vi.mock('@sentry/react/react-router', () => ({
  reactRouterBrowserTracingIntegration: vi.fn(() => ({ name: 'BrowserTracing' }))
}))

vi.mock('posthog-js', () => ({
  default: { init: mockPostHogInit }
}))

vi.mock('@/lib/env', () => ({
  getSentryDsn: vi.fn(() => 'https://example@sentry.io/123'),
  getRelease: vi.fn(() => 'v1.0.0'),
  getPostHogKey: vi.fn(() => 'phc_abc123'),
  getPostHogHost: vi.fn(() => 'https://eu.i.posthog.com')
}))

describe('instrument', () => {
  beforeEach(() => {
    vi.resetModules()
    mockSentryInit.mockClear()
    mockPostHogInit.mockClear()
  })

  it('always initializes Sentry', async () => {
    await import('@/src/instrument')

    expect(mockSentryInit).toHaveBeenCalledWith(
      expect.objectContaining({ dsn: 'https://example@sentry.io/123', release: 'v1.0.0' })
    )
  })

  it('names transactions by route', async () => {
    await import('@/src/instrument')

    expect(mockSentryInit).toHaveBeenCalledWith(
      expect.objectContaining({ integrations: [{ name: 'BrowserTracing' }] })
    )
  })

  it('records nobody: only signing in starts PostHog', async () => {
    await import('@/src/instrument')

    expect(mockPostHogInit).not.toHaveBeenCalled()
  })
})
