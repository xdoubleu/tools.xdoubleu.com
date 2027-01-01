import { pushConfig, pushPost } from '../lib/push'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('push helpers', () => {
  it('reads a valid config and refuses an invalid or failed one', async () => {
    const json = vi.fn<() => Promise<unknown>>(async () => ({ enabled: true, publicKey: 'pub' }))
    const stub = vi.fn(async () => ({ ok: true, json }))
    vi.stubGlobal('fetch', stub)
    expect(await pushConfig()).toEqual({ enabled: true, publicKey: 'pub' })
    expect(stub).toHaveBeenCalledWith('/push/config')

    json.mockResolvedValueOnce({ enabled: 'yes', publicKey: 'pub' })
    expect(await pushConfig()).toBeNull()
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ ok: true, json: vi.fn(async () => null) }))
    )
    expect(await pushConfig()).toBeNull()
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ ok: false }))
    )
    expect(await pushConfig()).toBeNull()
  })

  it('posts JSON, with an empty object when no body is given', async () => {
    const stub = vi.fn(async () => ({ ok: true }))
    vi.stubGlobal('fetch', stub)
    await pushPost('/push/test')
    expect(stub).toHaveBeenCalledWith('/push/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{}'
    })
    await pushPost('/push/subscriptions', { endpoint: 'a' })
    expect(stub).toHaveBeenLastCalledWith(
      '/push/subscriptions',
      expect.objectContaining({ body: '{"endpoint":"a"}' })
    )
  })
})
