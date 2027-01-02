import { render } from '@testing-library/react'

const mockTrack = vi.fn()
vi.mock('@/lib/analytics', () => ({ track: (...a: unknown[]) => mockTrack(...a) }))

import {
  appOf,
  imageSource,
  IMAGE_SLOW_MS,
  MAX_EVENTS_PER_PAGE,
  reportImage,
  resetPageBudget,
  SCREEN_SLOW_MS,
  useSlowScreen,
  withinPageBudget
} from '@/lib/uxTiming'

function Probe() {
  useSlowScreen()
  return null
}

function stubEntry(_url: string, duration: number, transferSize: number) {
  const entry = {
    name: '',
    entryType: 'resource',
    startTime: 0,
    duration,
    transferSize,
    toJSON: () => ({})
  }
  vi.spyOn(performance, 'getEntriesByName').mockReturnValue([entry])
}

describe('uxTiming', () => {
  beforeEach(() => {
    mockTrack.mockClear()
    resetPageBudget()
    if (!performance.getEntriesByName) {
      performance.getEntriesByName = () => []
    }
    window.history.pushState({}, '', '/books/library')
  })
  afterEach(() => {
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  it('names the app and image source', () => {
    expect(appOf('/books/library')).toBe('books')
    expect(appOf('/')).toBe('home')
    expect(imageSource('/api/covers/1')).toBe('cover_api')
    expect(imageSource('https://cdn.cloudflare.steamstatic.com/a.jpg')).toBe('steam')
    expect(imageSource('https://assets.hardcover.app/a.jpg')).toBe('hardcover')
    expect(imageSource('https://img.example/a.jpg')).toBe('other')
    expect(imageSource('https://steamstatic.com/a.jpg')).toBe('steam')
    expect(imageSource('https://evilsteamstatic.com/a.jpg')).toBe('other')
    expect(imageSource('https://steamcdn-a.akamaihd.net.evil.test/a.jpg')).toBe('other')
    expect(imageSource('http://[bad')).toBe('other')
  })

  it('reports an image slower than the threshold with source and duration', () => {
    stubEntry('', IMAGE_SLOW_MS + 100, 500)
    reportImage('load', 'https://assets.hardcover.app/a.jpg', 0, () => 0)
    expect(mockTrack).toHaveBeenCalledWith('image_slow', {
      route: '/books/library',
      app: 'books',
      source: 'hardcover',
      cache_hit: false,
      duration_ms: IMAGE_SLOW_MS + 100
    })
  })

  it('ignores fast and cached images', () => {
    stubEntry('', IMAGE_SLOW_MS - 1, 500)
    reportImage('load', 'https://img.example/a.jpg', 0, () => 0)
    stubEntry('', IMAGE_SLOW_MS + 500, 0)
    reportImage('load', 'https://img.example/a.jpg', 0, () => 0)
    expect(mockTrack).not.toHaveBeenCalled()
  })

  it('falls back to wall-clock time without a resource entry', () => {
    vi.spyOn(performance, 'getEntriesByName').mockReturnValue([])
    vi.spyOn(performance, 'now').mockReturnValue(5000)
    reportImage('load', 'https://img.example/a.jpg', 0, () => 0)
    expect(mockTrack).toHaveBeenCalledWith(
      'image_slow',
      expect.objectContaining({ duration_ms: 5000, cache_hit: false })
    )
  })

  it('falls back when the src cannot be resolved', () => {
    vi.spyOn(performance, 'now').mockReturnValue(4000)
    reportImage('load', 'http://[bad', 0, () => 0)
    expect(mockTrack).toHaveBeenCalledWith(
      'image_slow',
      expect.objectContaining({ duration_ms: 4000 })
    )
  })

  it('reports failures regardless of duration', () => {
    stubEntry('', 10, 0)
    reportImage('error', 'https://img.example/a.jpg', 0, () => 0)
    expect(mockTrack).toHaveBeenCalledWith('image_failed', expect.any(Object))
  })

  it('samples', () => {
    stubEntry('', 3000, 1)
    reportImage('load', 'https://img.example/a.jpg', 0, () => 0.99)
    expect(mockTrack).not.toHaveBeenCalled()
  })

  it('rate-limits per page and resets on navigation', () => {
    stubEntry('', 3000, 1)
    window.history.pushState({}, '', '/games/library')
    for (let i = 0; i < MAX_EVENTS_PER_PAGE + 10; i++) {
      reportImage('load', 'https://img.example/a.jpg', 0, () => 0)
    }
    expect(mockTrack).toHaveBeenCalledTimes(MAX_EVENTS_PER_PAGE)
    expect(withinPageBudget('image_slow')).toBe(false)
    expect(withinPageBudget('image_slow', '/other')).toBe(true)
  })

  it('sends screen_slow once when loading outlasts the threshold', () => {
    vi.useFakeTimers()
    window.history.pushState({}, '', '/todos')
    render(
      <>
        <Probe />
        <Probe />
      </>
    )
    vi.advanceTimersByTime(SCREEN_SLOW_MS - 1)
    expect(mockTrack).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(mockTrack).toHaveBeenCalledTimes(1)
    expect(mockTrack).toHaveBeenCalledWith('screen_slow', {
      route: '/todos',
      app: 'todos',
      duration_ms: expect.any(Number)
    })
  })

  it('stays silent when loading finishes in time', () => {
    vi.useFakeTimers()
    window.history.pushState({}, '', '/recipes')
    const { unmount } = render(<Probe />)
    vi.advanceTimersByTime(SCREEN_SLOW_MS - 1)
    unmount()
    vi.advanceTimersByTime(SCREEN_SLOW_MS)
    expect(mockTrack).not.toHaveBeenCalled()
  })
})
