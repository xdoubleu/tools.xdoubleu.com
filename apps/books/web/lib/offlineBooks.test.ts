import { cachedPdf, isKept, keepBook, readKept, removeKept } from './offlineBooks'

const webpub = vi.hoisted(() => ({
  warmWebPub: vi.fn(),
  isWebPubWarm: vi.fn(),
  evictWebPub: vi.fn()
}))

vi.mock('./webpubCache', () => webpub)

const stores = new Map<string, Map<string, Response>>()
const cache = (name: string) => {
  let entries = stores.get(name)
  if (!entries) {
    entries = new Map()
    stores.set(name, entries)
  }
  const store = entries
  return {
    match: vi.fn(async (key: string) => store.get(key)?.clone()),
    put: vi.fn(async (key: string, response: Response) => void store.set(key, response)),
    delete: vi.fn(async (key: string) => store.delete(key)),
    keys: vi.fn(async () =>
      [...store.keys()].map((key) => new Request(new URL(key, 'https://books.test')))
    )
  }
}

const fetchMock = vi.fn()

beforeEach(() => {
  localStorage.clear()
  stores.clear()
  vi.clearAllMocks()
  webpub.warmWebPub.mockResolvedValue(undefined)
  webpub.isWebPubWarm.mockResolvedValue(false)
  webpub.evictWebPub.mockResolvedValue(undefined)
  fetchMock.mockImplementation(async (url: string) => {
    if (url === '/e-tombs/read') return new Response('<html>reader</html>')
    return new Response('pdf-bytes')
  })
  vi.stubGlobal('caches', { open: vi.fn(async (name: string) => cache(name)) })
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

const epub = { bookId: 'b1', entryId: 'e1', title: 'The Tombs of Atuan', format: 'epub' as const }
const pdf = {
  bookId: 'b2',
  entryId: 'e2',
  title: 'A PDF',
  format: 'pdf' as const,
  file: 'https://r2.example/book.pdf'
}

describe('offline books', () => {
  it('keeps an EPUB: warms its WebPub and reader page, and lists it', async () => {
    expect(readKept()).toEqual([])
    expect(isKept('b1')).toBe(false)
    await keepBook(epub)
    expect(webpub.warmWebPub).toHaveBeenCalledWith('b1')
    expect(fetchMock).toHaveBeenCalledWith('/e1/read')
    expect(stores.get('pages')?.has('/e1/read')).toBe(true)
    expect(isKept('b1')).toBe(true)
    expect(readKept()).toMatchObject([
      { bookId: 'b1', entryId: 'e1', title: 'The Tombs of Atuan', format: 'epub' }
    ])
  })

  it('does not re-download an EPUB already kept and warm', async () => {
    localStorage.setItem(
      'offline:books',
      JSON.stringify([{ ...epub, keptAt: '2029-01-01T00:00:00Z' }])
    )
    stores.set('pages', new Map([['/e1/read', new Response('<html>')]]))
    webpub.isWebPubWarm.mockResolvedValue(true)
    await keepBook(epub)
    expect(webpub.warmWebPub).not.toHaveBeenCalled()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(readKept()).toHaveLength(1)
  })

  it('warms an already-listed EPUB again when its cache was evicted', async () => {
    localStorage.setItem(
      'offline:books',
      JSON.stringify([{ ...epub, keptAt: '2029-01-01T00:00:00Z' }])
    )
    stores.set('pages', new Map([['/e1/read', new Response('<html>')]]))
    await keepBook(epub)
    expect(webpub.warmWebPub).toHaveBeenCalledWith('b1')
    expect(readKept()).toHaveLength(1)
  })

  it('keeps a PDF as bytes and reads it back, without fetching it again', async () => {
    await keepBook(pdf)
    expect(fetchMock).toHaveBeenCalledWith(pdf.file, { credentials: 'include' })
    expect(stores.get('tools-books-files')?.has('/offline-pdf/b2')).toBe(true)
    expect(await (await cachedPdf('b2'))?.text()).toBe('pdf-bytes')
    fetchMock.mockClear()
    await keepBook(pdf)
    expect(fetchMock).not.toHaveBeenCalled()
    expect(isKept('b2')).toBe(true)
  })

  it('fails without listing the book when the reader page or file cannot be fetched', async () => {
    fetchMock.mockImplementationOnce(async () => new Response('no', { status: 404 }))
    await expect(keepBook(epub)).rejects.toThrow('reader page')
    expect(isKept('b1')).toBe(false)

    fetchMock.mockImplementationOnce(async () => new Response('no', { status: 403 }))
    await expect(keepBook(pdf)).rejects.toThrow('PDF request')
    expect(isKept('b2')).toBe(false)

    webpub.warmWebPub.mockRejectedValueOnce(new Error('manifest'))
    await expect(keepBook(epub)).rejects.toThrow('manifest')
    expect(isKept('b1')).toBe(false)
  })

  it('refuses a PDF with no file address', async () => {
    await expect(keepBook({ ...epub, format: 'pdf' })).rejects.toThrow('no PDF file')
  })

  it('removes the book from the list and clears its caches and position', async () => {
    await keepBook(epub)
    localStorage.setItem(
      'offline:position:b1',
      JSON.stringify({ percent: 40, position: { page: 3 }, pending: false })
    )
    await removeKept('b1')
    expect(isKept('b1')).toBe(false)
    expect(webpub.evictWebPub).toHaveBeenCalledWith('b1')
    expect(stores.get('pages')?.has('/e1/read')).toBe(false)
    expect(localStorage.getItem('offline:position:b1')).toBeNull()
  })

  it('ignores corrupt stored metadata', () => {
    localStorage.setItem('offline:books', 'not json')
    expect(readKept()).toEqual([])
    localStorage.setItem(
      'offline:books',
      JSON.stringify([{ bookId: 1 }, { ...epub, keptAt: '2029-01-01T00:00:00Z' }])
    )
    expect(readKept()).toHaveLength(1)
    localStorage.setItem('offline:books', JSON.stringify(epub))
    expect(readKept()).toEqual([])
  })

  it('does nothing to caches when the browser has no Cache API', async () => {
    vi.stubGlobal('caches', undefined)
    await expect(cachedPdf('b2')).resolves.toBeUndefined()
    await expect(removeKept('b2')).resolves.toBeUndefined()
    localStorage.setItem(
      'offline:books',
      JSON.stringify([{ ...pdf, keptAt: '2029-01-01T00:00:00Z' }])
    )
    await keepBook(pdf).catch(() => undefined)
  })
})
