import { useEffect } from 'react'
import { track } from '@/lib/analytics'

export const IMAGE_SLOW_MS = 1500
export const SCREEN_SLOW_MS = 3000
/** Share of slow or failed images reported; screens are rare enough to always report. */
const IMAGE_SAMPLE_RATE = 0.5
/** Events of one name per page visit, so a long list sends a handful, not hundreds. */
export const MAX_EVENTS_PER_PAGE = 5

export type ImageSource = 'cover_api' | 'steam' | 'hardcover' | 'other'

/** Clears the per-page counters. */
export function resetPageBudget(): void {
  sent.clear()
  sentPath = ''
}

const sent = new Map<string, number>()
let sentPath = ''

/** True while this page visit still has budget for `event`; resets when the route changes. */
export function withinPageBudget(
  event: string,
  path = window.location.pathname,
  max = MAX_EVENTS_PER_PAGE
): boolean {
  if (path !== sentPath) {
    sent.clear()
    sentPath = path
  }
  const n = sent.get(event) ?? 0
  if (n >= max) return false
  sent.set(event, n + 1)
  return true
}

/** The first path segment names the app (`/books/…` → `books`). */
export function appOf(path: string): string {
  return path.split('/')[1] || 'home'
}

/** The host is the domain or a subdomain of it, never merely ending in its text. */
function onDomain(host: string, domain: string): boolean {
  return host === domain || host.endsWith(`.${domain}`)
}

export function imageSource(src: string): ImageSource {
  let host: string
  try {
    host = new URL(src, window.location.origin).hostname
  } catch {
    return 'other'
  }
  if (host === window.location.hostname) return 'cover_api'
  if (onDomain(host, 'steamstatic.com') || onDomain(host, 'steamcdn-a.akamaihd.net')) {
    return 'steam'
  }
  if (onDomain(host, 'hardcover.app')) return 'hardcover'
  return 'other'
}

interface ImageTiming {
  durationMs: number
  cached: boolean
}

function isResourceTiming(e: PerformanceEntry): e is PerformanceResourceTiming {
  return 'transferSize' in e
}

/** Prefers Resource Timing (true network duration, `transferSize === 0` for cache hits). */
function measure(src: string, startedAt: number): ImageTiming {
  const fallback = performance.now() - startedAt
  const entry = performance
    .getEntriesByName(new URL(src, window.location.origin).href, 'resource')
    .findLast(isResourceTiming)
  if (!entry) return { durationMs: fallback, cached: false }
  return { durationMs: entry.duration || fallback, cached: entry.transferSize === 0 }
}

/** Reports a loaded image as `image_slow` past the threshold, or a failed one as `image_failed`. */
export function reportImage(
  outcome: 'load' | 'error',
  src: string,
  startedAt: number,
  random: () => number = Math.random
): void {
  let timing: ImageTiming
  try {
    timing = measure(src, startedAt)
  } catch {
    timing = { durationMs: performance.now() - startedAt, cached: false }
  }
  const event = outcome === 'error' ? 'image_failed' : 'image_slow'
  if (outcome === 'load' && (timing.cached || timing.durationMs < IMAGE_SLOW_MS)) return
  if (random() >= IMAGE_SAMPLE_RATE) return
  const path = window.location.pathname
  if (!withinPageBudget(event, path)) return
  track(event, {
    route: path,
    app: appOf(path),
    source: imageSource(src),
    cache_hit: timing.cached,
    duration_ms: Math.round(timing.durationMs)
  })
}

/** Sends `screen_slow` once per page visit when a loading placeholder stays mounted past the threshold. */
export function useSlowScreen(thresholdMs: number = SCREEN_SLOW_MS): void {
  useEffect(() => {
    const startedAt = performance.now()
    const path = window.location.pathname
    const id = window.setTimeout(() => {
      if (!withinPageBudget('screen_slow', path, 1)) return
      track('screen_slow', {
        route: path,
        app: appOf(path),
        duration_ms: Math.round(performance.now() - startedAt)
      })
    }, thresholdMs)
    return () => window.clearTimeout(id)
  }, [thresholdMs])
}
