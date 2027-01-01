import { clearSavedPosition } from './positionSaver'
import type { ReaderFormat } from './readerSettings'
import { evictWebPub, isWebPubWarm, warmWebPub } from './webpubCache'

/** The element the offline books list is put in on the settings page. */
export const OFFLINE_BOOKS_ID = 'offline-books'

const KEY = 'offline:books'
const PDF_CACHE = 'tools-books-files'
const PAGES_CACHE = 'pages'

export interface KeptBook {
  bookId: string
  entryId: string
  title: string
  format: ReaderFormat
  keptAt: string
}

export interface KeepBookInput {
  bookId: string
  entryId: string
  title: string
  format: ReaderFormat
  file?: string
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

function isFormat(value: unknown): value is ReaderFormat {
  return value === 'epub' || value === 'pdf'
}

function isKeptBook(value: unknown): value is KeptBook {
  return (
    isRecord(value) &&
    typeof value.bookId === 'string' &&
    typeof value.entryId === 'string' &&
    typeof value.title === 'string' &&
    isFormat(value.format) &&
    typeof value.keptAt === 'string'
  )
}

/** The books kept on this device, newest first. */
export function readKept(): KeptBook[] {
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) return []
    const data: unknown = JSON.parse(raw)
    if (!Array.isArray(data)) return []
    return data.filter(isKeptBook).sort((a, b) => b.keptAt.localeCompare(a.keptAt))
  } catch {
    return []
  }
}

function writeKept(books: KeptBook[]) {
  try {
    localStorage.setItem(KEY, JSON.stringify(books))
  } catch {
    // Storage is full or blocked.
  }
}

export function isKept(bookId: string): boolean {
  return readKept().some((book) => book.bookId === bookId)
}

function pdfKey(bookId: string) {
  return `/offline-pdf/${bookId}`
}

function readerPath(entryId: string) {
  return `/${entryId}/read`
}

/** The PDF bytes kept for offline reading, if any. */
export async function cachedPdf(bookId: string): Promise<Blob | undefined> {
  if (typeof caches === 'undefined') return undefined
  const hit = await (await caches.open(PDF_CACHE)).match(pdfKey(bookId))
  return hit ? hit.blob() : undefined
}

async function warmReaderPage(entryId: string) {
  if (typeof caches === 'undefined') return
  const cache = await caches.open(PAGES_CACHE)
  if (await cache.match(readerPath(entryId))) return
  const response = await fetch(readerPath(entryId))
  if (!response.ok) throw new Error(`reader page request failed: ${response.status}`)
  await cache.put(readerPath(entryId), response.clone())
}

/** Keeps a book on this device: its pages or PDF bytes, and the reader page itself. */
export async function keepBook(input: KeepBookInput): Promise<void> {
  const existing = readKept()
  const already = existing.some((book) => book.bookId === input.bookId)
  if (input.format === 'epub') {
    if (!(already && (await isWebPubWarm(input.bookId)))) await warmWebPub(input.bookId)
  } else if (!(already && (await cachedPdf(input.bookId)))) {
    if (!input.file) throw new Error('no PDF file to keep')
    const response = await fetch(input.file, { credentials: 'include' })
    if (!response.ok) throw new Error(`PDF request failed: ${response.status}`)
    await (await caches.open(PDF_CACHE)).put(pdfKey(input.bookId), response.clone())
  }
  await warmReaderPage(input.entryId)
  if (!already) {
    writeKept([
      ...existing,
      {
        bookId: input.bookId,
        entryId: input.entryId,
        title: input.title,
        format: input.format,
        keptAt: new Date().toISOString()
      }
    ])
  }
}

/** Drops a book and everything kept for it on this device. */
export async function removeKept(bookId: string): Promise<void> {
  const existing = readKept()
  const book = existing.find((one) => one.bookId === bookId)
  writeKept(existing.filter((one) => one.bookId !== bookId))
  await evictWebPub(bookId)
  clearSavedPosition(bookId)
  if (typeof caches === 'undefined') return
  await (await caches.open(PDF_CACHE)).delete(pdfKey(bookId))
  if (book) await (await caches.open(PAGES_CACHE)).delete(readerPath(book.entryId))
}
