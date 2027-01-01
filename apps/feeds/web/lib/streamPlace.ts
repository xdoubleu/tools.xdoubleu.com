import { pageAt } from './paging'

const KEY = 'feeds:stream-place'

export interface StreamPlace {
  path: string
  y: number
}

/** Remembers where in the stream an item was opened from. */
export function rememberStreamPlace(path: string, y = scrollY) {
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ path, y }))
  } catch {
    // Storage unavailable; the stream still opens at the top.
  }
}

/** Reads the remembered stream place without clearing it, so going back later still works. */
export function readStreamPlace(): StreamPlace | null {
  try {
    const raw = sessionStorage.getItem(KEY)
    if (!raw) return null
    // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion -- written above as JSON
    const place = JSON.parse(raw) as StreamPlace
    return typeof place?.path === 'string' && typeof place?.y === 'number' ? place : null
  } catch {
    return null
  }
}

function pageKey(path: string) {
  try {
    return pageAt(new URL(path, 'http://page.invalid'))
  } catch {
    return ''
  }
}

/** Takes the remembered place once the stream itself is shown again. */
export function takeStreamPlace(path = location.pathname + location.search): StreamPlace | null {
  const place = readStreamPlace()
  if (!place || pageKey(place.path) !== pageKey(path)) return null
  try {
    sessionStorage.removeItem(KEY)
  } catch {
    // It can be left behind; reading it again does no harm.
  }
  return place
}
