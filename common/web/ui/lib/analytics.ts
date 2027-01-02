import posthog from 'posthog-js'
import { getPostHogHost, getPostHogKey } from '@/lib/env'
import { scrubPostHogEvent } from '@/lib/scrubUrl'

/**
 * Starts PostHog analytics and session replay for a signed-in person. Never called for
 * anyone else: public visitors didn't agree to be recorded. No key (local dev) leaves
 * it off.
 */
export function startAnalytics(userId: string): void {
  const key = getPostHogKey()
  if (!key) return
  if (!posthog.__loaded) {
    posthog.init(key, {
      api_host: getPostHogHost(),
      person_profiles: 'identified_only',
      capture_pageview: 'history_change',
      capture_pageleave: true,
      autocapture: true,
      capture_dead_clicks: true,
      // Native Web Vitals ($web_vitals: LCP/INP/CLS/FCP per $pathname and device).
      capture_performance: { web_vitals: true },
      // Replay and autocapture skip `.ph-no-capture` (MFA secrets, recovery codes).
      before_send: scrubPostHogEvent
    })
  }
  if (posthog.get_distinct_id() !== userId) posthog.identify(userId)
}

/** Captures a custom PostHog event; a no-op until `startAnalytics` has run. */
export function track(event: string, properties?: Record<string, unknown>): void {
  if (!posthog.__loaded) return
  posthog.capture(event, properties)
}
