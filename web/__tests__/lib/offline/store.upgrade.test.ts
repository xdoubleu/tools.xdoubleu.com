/** @vitest-environment node */
import 'fake-indexeddb/auto'
import { listQueued, loadEntry } from '@/lib/offline/store'

function open(version?: number, upgrade?: (db: IDBDatabase) => void): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open('tools-offline', version)
    req.onupgradeneeded = () => upgrade?.(req.result)
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error ?? new Error('open failed'))
  })
}

async function put(db: IDBDatabase, store: string, value: unknown, key: string) {
  const tx = db.transaction(store, 'readwrite')
  tx.objectStore(store).put(value, key)
  await new Promise<void>((resolve) => (tx.oncomplete = () => resolve()))
  db.close()
}

async function countBooks(): Promise<number> {
  const db = await open()
  const req = db.transaction('books', 'readonly').objectStore('books').count()
  const count = await new Promise<number>((resolve) => {
    req.onsuccess = () => resolve(req.result)
  })
  db.close()
  return count
}

describe('offline store upgrade', () => {
  beforeEach(() => {
    vi.resetModules()
  })

  it('adds the queue stores to a version 1 database and keeps its entries', async () => {
    const db = await open(1, (old) => {
      old.createObjectStore('swr')
      old.createObjectStore('meta')
    })
    await put(db, 'swr', { data: 'kept', savedAt: 1 }, 'k')

    expect(await loadEntry('k')).toEqual({ data: 'kept', savedAt: 1 })
    expect(await listQueued()).toEqual([])
  })

  it('throws away the books downloaded before Books had its own address', async () => {
    await put(await open(3), 'books', { size: 4 }, 'b1:epub')
    expect(await countBooks()).toBe(1)

    const store = await import('@/lib/offline/store')
    expect(await store.loadEntry('k')).toEqual({ data: 'kept', savedAt: 1 })
    expect(await countBooks()).toBe(0)
  })
})
