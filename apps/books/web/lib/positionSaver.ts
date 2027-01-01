import type { ReaderLocation, ReaderPosition } from './readerPosition'

/** How long someone stays on a page before it is saved. */
const DELAY_MS = 2000
const KEY = 'offline:position:'

interface StoredPosition {
  percent: number
  position?: ReaderPosition
  readAt?: string
  pending?: boolean
}

interface SavedResume {
  percent: number
  position?: ReaderPosition
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

function isPosition(value: unknown): value is ReaderPosition {
  if (!isRecord(value)) return false
  if (typeof value.page === 'number') return true
  return typeof value.href === 'string' && typeof value.offset === 'number'
}

function readStored(bookId: string): StoredPosition | null {
  try {
    const raw = localStorage.getItem(KEY + bookId)
    if (!raw) return null
    const data: unknown = JSON.parse(raw)
    if (!isRecord(data) || typeof data.percent !== 'number') return null
    const position = isPosition(data.position) ? data.position : undefined
    const readAt = typeof data.readAt === 'string' ? data.readAt : undefined
    const pending = data.pending === true
    return position === undefined
      ? { percent: data.percent, readAt, pending }
      : { percent: data.percent, position, readAt, pending }
  } catch {
    return null
  }
}

function writeStored(bookId: string, value: StoredPosition) {
  try {
    localStorage.setItem(KEY + bookId, JSON.stringify(value))
  } catch {
    // Storage is full or blocked; the page keeps working without the local copy.
  }
}

/** Where reading stopped on this device, with its percentage, for the reader to resume. */
export function savedResume(bookId: string): SavedResume | undefined {
  const stored = readStored(bookId)
  if (!stored) return undefined
  return stored.position === undefined
    ? { percent: stored.percent }
    : { percent: stored.percent, position: stored.position }
}

export function clearSavedPosition(bookId: string) {
  try {
    localStorage.removeItem(KEY + bookId)
  } catch {
    // nothing to clear
  }
}

function pendingBody(bookId: string): string | null {
  const stored = readStored(bookId)
  if (!stored || stored.pending !== true) return null
  return JSON.stringify({
    percent: stored.percent,
    ...(stored.position ? { position: stored.position } : {}),
    ...(stored.readAt ? { readAt: stored.readAt } : {})
  })
}

function markSynced(bookId: string) {
  const stored = readStored(bookId)
  if (stored) writeStored(bookId, { ...stored, pending: false })
}

/**
 * Sends where someone is once they stay there, and at once when they leave: a hidden
 * page can be stopped before the wait is over. With a book id the latest place is kept
 * on the device and retried until the server has it.
 */
export function savePositions(address: string, bookId?: string) {
  let unsaved: string | null = null
  let timer: number | undefined

  const deliver = (body: string) =>
    fetch(address, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body,
      keepalive: true
    })
      .then((answer) => {
        if (!answer.ok) throw new Error(`position refused: ${answer.status}`)
        if (bookId) markSynced(bookId)
      })
      .catch(() => undefined)

  const flush = () => {
    window.clearTimeout(timer)
    const body = (bookId ? pendingBody(bookId) : null) ?? unsaved
    unsaved = null
    if (body === null) return
    void deliver(body)
  }

  const retry = () => {
    if (!bookId) return
    const pending = pendingBody(bookId)
    if (pending) void deliver(pending)
  }

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') flush()
  })
  window.addEventListener('pagehide', flush)
  window.addEventListener('online', retry)
  retry()

  const save = ({ fraction, position }: ReaderLocation) => {
    const payload = {
      percent: Math.round(fraction * 100),
      ...(position ? { position } : {}),
      readAt: new Date().toISOString()
    }
    unsaved = JSON.stringify(payload)
    if (bookId) writeStored(bookId, { ...payload, pending: true })
    window.clearTimeout(timer)
    timer = window.setTimeout(flush, DELAY_MS)
  }
  return { save, flush }
}
