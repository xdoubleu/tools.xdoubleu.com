import {
  probeGateway,
  configureGateway,
  revertGateway,
  setGatewayKey,
  clearGatewayKey,
  gatewaySupportsUpdateKey,
  gatewayNeedsUpdate,
  REQUIRED_GATEWAY_VERSION,
  type GatewayStatus
} from './gatewayClient'

// jsdom may not ship AbortSignal.timeout; the real targets (modern browsers)
// all do.
if (typeof AbortSignal.timeout !== 'function') {
  Object.defineProperty(AbortSignal, 'timeout', {
    value: () => new AbortController().signal,
    configurable: true
  })
}

const mockFetch = vi.fn()

beforeEach(() => {
  mockFetch.mockReset()
  vi.stubGlobal('fetch', mockFetch)
})

function jsonResponse(body: unknown, ok = true, status = 200) {
  return {
    ok,
    status,
    json: () => Promise.resolve(body)
  }
}

const SAMPLE_STATUS = {
  version: 1,
  release: 'abc1234',
  kobos: [
    {
      volumePath: '/Volumes/KOBOeReader',
      serial: 'N418ABCD1234',
      currentEndpoint: 'https://storeapi.kobo.com'
    }
  ]
}

describe('probeGateway', () => {
  it('returns the status when the gateway responds', async () => {
    mockFetch.mockResolvedValue(jsonResponse(SAMPLE_STATUS))

    const status = await probeGateway()

    expect(status).toEqual(SAMPLE_STATUS)
    expect(mockFetch).toHaveBeenCalledWith(
      'https://127.0.0.1:41132/status',
      expect.objectContaining({ signal: expect.anything() })
    )
  })

  it('returns null when the fetch fails (gateway not running)', async () => {
    mockFetch.mockRejectedValue(new TypeError('fetch failed'))

    expect(await probeGateway()).toBeNull()
  })

  it('returns null on a non-OK response', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ error: 'nope' }, false, 403))

    expect(await probeGateway()).toBeNull()
  })
})

describe('configureGateway', () => {
  it('POSTs the sync URL and returns serial + original endpoint', async () => {
    mockFetch.mockResolvedValue(
      jsonResponse({ serial: 'N418ABCD1234', originalEndpoint: 'https://storeapi.kobo.com' })
    )

    const res = await configureGateway('https://api.example.com/books/kobo/TOKEN')

    expect(res).toEqual({
      serial: 'N418ABCD1234',
      originalEndpoint: 'https://storeapi.kobo.com'
    })
    expect(mockFetch).toHaveBeenCalledWith('https://127.0.0.1:41132/configure', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ syncUrl: 'https://api.example.com/books/kobo/TOKEN' })
    })
  })

  it('includes volumePath when given', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ serial: 'S', originalEndpoint: '' }))

    await configureGateway('https://api.example.com/books/kobo/TOKEN', '/Volumes/KOBO2')

    // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion
    const body = JSON.parse((mockFetch.mock.calls[0][1] as RequestInit).body as string)
    expect(body.volumePath).toBe('/Volumes/KOBO2')
  })

  it('surfaces the gateway error message on failure', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ error: 'no Kobo volume found' }, false, 404))

    await expect(configureGateway('https://api.example.com/books/kobo/TOKEN')).rejects.toThrow(
      'no Kobo volume found'
    )
  })

  it('falls back to a status message when the error body is not JSON', async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 500,
      json: () => Promise.reject(new Error('not json'))
    })

    await expect(configureGateway('https://api.example.com/books/kobo/TOKEN')).rejects.toThrow(
      'Gateway request failed (500)'
    )
  })
})

describe('revertGateway', () => {
  it('POSTs the target endpoint', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ serial: 'N418ABCD1234' }))

    const res = await revertGateway('https://storeapi.kobo.com')

    expect(res).toEqual({ serial: 'N418ABCD1234' })
    // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion
    const body = JSON.parse((mockFetch.mock.calls[0][1] as RequestInit).body as string)
    expect(body).toEqual({ targetEndpoint: 'https://storeapi.kobo.com' })
  })
})

describe('Kobo Gateway update key', () => {
  it('hands the key to the helper', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ updateKey: true }))

    const res = await setGatewayKey('secret')

    expect(res).toEqual({ updateKey: true })
    expect(mockFetch).toHaveBeenCalledWith(
      'https://127.0.0.1:41132/key',
      expect.objectContaining({ method: 'POST', body: JSON.stringify({ token: 'secret' }) })
    )
  })

  it('forgets the key', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ updateKey: false }))

    const res = await clearGatewayKey()

    expect(res).toEqual({ updateKey: false })
    expect(mockFetch).toHaveBeenCalledWith(
      'https://127.0.0.1:41132/key',
      expect.objectContaining({ method: 'DELETE' })
    )
  })

  it('is only for helpers that support keys', () => {
    expect(gatewaySupportsUpdateKey({ version: 2, release: 'a', kobos: [] })).toBe(false)
    expect(gatewaySupportsUpdateKey({ version: 3, release: 'a', kobos: [] })).toBe(true)
  })
})

describe('REQUIRED_GATEWAY_VERSION', () => {
  it('is a positive integer', () => {
    expect(REQUIRED_GATEWAY_VERSION).toBeGreaterThanOrEqual(1)
  })
})

describe('gatewayNeedsUpdate', () => {
  function status(overrides: Partial<GatewayStatus> = {}): GatewayStatus {
    return { version: REQUIRED_GATEWAY_VERSION, release: 'abc1234', kobos: [], ...overrides }
  }

  function withEnv(koboGatewayRelease: string) {
    window.__ENV__ = {
      API_URL: '',
      SENTRY_DSN_WEB: '',
      RELEASE: '',
      KOBO_GATEWAY_RELEASE: koboGatewayRelease,
      POSTHOG_KEY: '',
      POSTHOG_HOST: '',
      POCKET_ID: ''
    }
  }

  it('is true when the protocol version is below the required minimum', () => {
    withEnv('abc1234')

    expect(gatewayNeedsUpdate(status({ version: REQUIRED_GATEWAY_VERSION - 1 }))).toBe(true)
  })

  it('is true when the release does not match the bundled kobo-gateway release', () => {
    withEnv('current-sha')

    expect(gatewayNeedsUpdate(status({ release: 'stale-sha' }))).toBe(true)
  })

  it('is false when version and release both match', () => {
    withEnv('abc1234')

    expect(gatewayNeedsUpdate(status({ release: 'abc1234' }))).toBe(false)
  })

  it('is false when the bundled kobo-gateway release is a local dev build', () => {
    withEnv('dev')

    expect(gatewayNeedsUpdate(status({ release: 'stale-sha' }))).toBe(false)
  })

  it('is false when the gateway itself is a local dev build', () => {
    withEnv('current-sha')

    expect(gatewayNeedsUpdate(status({ release: 'dev' }))).toBe(false)
  })

  it('lets a native gateway update itself through Sparkle', () => {
    withEnv('other-sha')

    expect(gatewayNeedsUpdate(status({ version: 3, release: 'stale-sha' }))).toBe(false)
  })
})
