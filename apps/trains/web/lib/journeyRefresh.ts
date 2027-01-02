/** Fetches the current page again to pick up a live journey's changes. */
export function fetchJourneyPage() {
  return fetch(location.href, { signal: AbortSignal.timeout(20_000) })
}
