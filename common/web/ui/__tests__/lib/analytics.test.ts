const posthog = vi.hoisted(() => ({
  __loaded: false,
  init: vi.fn(),
  identify: vi.fn(),
  capture: vi.fn(),
  get_distinct_id: vi.fn(() => 'anon-id')
}))

vi.mock('posthog-js', () => ({ default: posthog }))

vi.mock('@/lib/env', () => ({
  getPostHogKey: vi.fn(),
  getPostHogHost: vi.fn(() => 'https://eu.i.posthog.com')
}))

import { startAnalytics, track } from '@/lib/analytics'
import { getPostHogKey } from '@/lib/env'

beforeEach(() => {
  vi.clearAllMocks()
  posthog.__loaded = false
  posthog.get_distinct_id.mockReturnValue('anon-id')
  vi.mocked(getPostHogKey).mockReturnValue('phc_abc123')
})

describe('startAnalytics', () => {
  it('starts PostHog as the person who is signed in', () => {
    startAnalytics('user-1')

    expect(posthog.init).toHaveBeenCalledWith('phc_abc123', {
      api_host: 'https://eu.i.posthog.com',
      person_profiles: 'identified_only',
      capture_pageview: 'history_change',
      capture_pageleave: true,
      autocapture: true,
      capture_dead_clicks: true,
      capture_performance: { web_vitals: true },
      before_send: expect.any(Function)
    })
    expect(posthog.identify).toHaveBeenCalledWith('user-1')
  })

  it('does not start twice, but follows a change of person', () => {
    posthog.__loaded = true
    posthog.get_distinct_id.mockReturnValue('user-1')
    startAnalytics('user-1')
    expect(posthog.identify).not.toHaveBeenCalled()

    startAnalytics('user-2')
    expect(posthog.identify).toHaveBeenCalledWith('user-2')
    expect(posthog.init).not.toHaveBeenCalled()
  })

  it('stays off without a key', () => {
    vi.mocked(getPostHogKey).mockReturnValue('')
    startAnalytics('user-1')
    expect(posthog.init).not.toHaveBeenCalled()
    expect(posthog.identify).not.toHaveBeenCalled()
  })
})

describe('track', () => {
  it('captures the event once PostHog is initialised', () => {
    posthog.__loaded = true
    track('book_progress_updated', { source: 'progress_cell' })
    expect(posthog.capture).toHaveBeenCalledWith('book_progress_updated', {
      source: 'progress_cell'
    })
  })

  it('is a no-op when PostHog is not initialised', () => {
    track('book_progress_updated')
    expect(posthog.capture).not.toHaveBeenCalled()
  })
})
