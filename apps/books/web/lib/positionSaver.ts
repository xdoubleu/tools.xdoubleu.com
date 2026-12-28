import type { ReaderLocation } from './readerPosition'

/** How long someone stays on a page before it is saved. */
const DELAY_MS = 2000

/**
 * Sends where someone is once they stay there, and at once when they leave: a hidden
 * page can be stopped before the wait is over.
 */
export function savePositions(address: string) {
  let unsaved: string | null = null
  let timer: number | undefined

  const flush = () => {
    window.clearTimeout(timer)
    if (unsaved === null) return
    const body = unsaved
    unsaved = null
    // Reading goes on without it; the next page is saved again.
    fetch(address, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body,
      keepalive: true
    }).catch(() => undefined)
  }

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') flush()
  })
  window.addEventListener('pagehide', flush)

  const save = ({ fraction, position }: ReaderLocation) => {
    unsaved = JSON.stringify({
      percent: Math.round(fraction * 100),
      position,
      readAt: new Date().toISOString()
    })
    window.clearTimeout(timer)
    timer = window.setTimeout(flush, DELAY_MS)
  }
  return { save, flush }
}
