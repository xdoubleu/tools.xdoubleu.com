import { clearSavedPosition, savedResume, savePositions } from './positionSaver'

const sent = vi.fn()

beforeEach(() => {
  localStorage.clear()
  vi.useFakeTimers({ now: new Date('2029-06-15T12:00:00Z') })
  sent.mockReset().mockResolvedValue(new Response())
  vi.stubGlobal('fetch', sent)
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const at = (fraction: number) => ({ fraction, section: 0, position: { page: 3 } })
const bodies = () => sent.mock.calls.map(([, { body }]) => JSON.parse(body))

describe('savePositions', () => {
  it('sends only the page where someone stays', () => {
    const { save } = savePositions('/b1/position')
    save(at(0.1))
    vi.advanceTimersByTime(1000)
    save(at(0.256))
    vi.advanceTimersByTime(1999)
    expect(sent).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(sent.mock.calls[0][0]).toBe('/b1/position')
    expect(bodies()).toEqual([
      { percent: 26, position: { page: 3 }, readAt: '2029-06-15T12:00:01.000Z' }
    ])
  })

  it('sends it at once when the page is left, and only once', () => {
    const { save, flush } = savePositions('/b1/position')
    save(at(0.5))
    window.dispatchEvent(new Event('pagehide'))
    flush()
    vi.advanceTimersByTime(5000)
    expect(bodies()).toHaveLength(1)
  })

  it('sends it when the page is hidden, not when it shows again', () => {
    const { save } = savePositions('/b1/position')
    const state = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    save(at(0.5))
    document.dispatchEvent(new Event('visibilitychange'))
    expect(sent).not.toHaveBeenCalled()
    state.mockReturnValue('hidden')
    document.dispatchEvent(new Event('visibilitychange'))
    expect(sent).toHaveBeenCalledTimes(1)
    state.mockRestore()
  })

  it('goes on when sending fails', async () => {
    sent.mockRejectedValue(new Error('offline'))
    const { save, flush } = savePositions('/b1/position')
    save(at(0.5))
    flush()
    await vi.advanceTimersByTimeAsync(0)
    save(at(0.6))
    flush()
    expect(sent).toHaveBeenCalledTimes(2)
  })

  it('keeps the latest place and retries it after the network is back', async () => {
    sent.mockRejectedValueOnce(new Error('offline'))
    const { save, flush } = savePositions('/e-tombs/position', 'c-tombs')
    save(at(0.5))
    flush()
    await vi.advanceTimersByTimeAsync(0)
    expect(savedResume('c-tombs')).toEqual({ percent: 50, position: { page: 3 } })
    expect(JSON.parse(localStorage.getItem('offline:position:c-tombs') ?? '{}')).toMatchObject({
      percent: 50,
      pending: true
    })
    sent.mockResolvedValue(new Response())
    sent.mockClear()
    window.dispatchEvent(new Event('online'))
    await vi.advanceTimersByTimeAsync(0)
    expect(bodies()).toEqual([
      { percent: 50, position: { page: 3 }, readAt: '2029-06-15T12:00:00.000Z' }
    ])
    expect(JSON.parse(localStorage.getItem('offline:position:c-tombs') ?? '{}')).toMatchObject({
      pending: false
    })
  })

  it('sends a pending place when the reader opens again', async () => {
    localStorage.setItem(
      'offline:position:c-tombs',
      JSON.stringify({
        percent: 40,
        position: { href: 'c1.xhtml', offset: 7 },
        readAt: '2029-06-14T10:00:00Z',
        pending: true
      })
    )
    savePositions('/e-tombs/position', 'c-tombs')
    await vi.advanceTimersByTimeAsync(0)
    expect(bodies()).toEqual([
      { percent: 40, position: { href: 'c1.xhtml', offset: 7 }, readAt: '2029-06-14T10:00:00Z' }
    ])
    expect(savedResume('c-tombs')).toEqual({
      percent: 40,
      position: { href: 'c1.xhtml', offset: 7 }
    })
  })

  it('keeps the place when the server refuses it, and clears it on sign-out', async () => {
    sent.mockResolvedValue(new Response(null, { status: 422 }))
    const { save, flush } = savePositions('/e-tombs/position', 'c-tombs')
    save(at(0.25))
    flush()
    await vi.advanceTimersByTimeAsync(0)
    expect(JSON.parse(localStorage.getItem('offline:position:c-tombs') ?? '{}')).toMatchObject({
      pending: true
    })
    clearSavedPosition('c-tombs')
    expect(savedResume('c-tombs')).toBeUndefined()
    expect(localStorage.getItem('offline:position:c-tombs')).toBeNull()
  })
})
