import { fetchRefreshState, REFRESH_POLL_MS, reloadPage } from './refreshState'

const fetchMock = vi.fn()

beforeEach(() => {
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => vi.unstubAllGlobals())

describe('refreshState', () => {
  it('reads the refresh state with an optional signal', async () => {
    const state = { running: true, failed: false, processed: 1, total: 3 }
    fetchMock.mockResolvedValue(Response.json(state))
    const controller = new AbortController()
    expect(await fetchRefreshState(controller.signal)).toEqual(state)
    expect(fetchMock).toHaveBeenCalledWith('/refresh-state', { signal: controller.signal })
    expect(REFRESH_POLL_MS).toBeGreaterThan(0)
  })

  it('fails when the state cannot be read', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 500 }))
    await expect(fetchRefreshState()).rejects.toThrow('Could not read the refresh (500).')
  })

  it('reloads the page', () => {
    const reload = vi.fn()
    reloadPage({ reload })
    expect(reload).toHaveBeenCalledOnce()
  })
})
