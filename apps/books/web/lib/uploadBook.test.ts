import { uploadBook } from './uploadBook'

vi.mock('./checksum', () => ({ sha256Hex: async () => 'abc' }))

type Reply = { status?: number; body?: unknown }

const STORE = 'https://store.example/put'
const file = new File(['book'], 'walk.epub', { type: 'application/epub+zip' })
const about = { filename: 'walk.epub', contentType: 'application/epub+zip' }

let replies: Record<string, Reply[]>
type Call = { step: string; about?: unknown }
const calls: Call[] = []

/** Answers each step in turn; the last answer stays. */
function answer(url: string, init: RequestInit): Response {
  const sent = url === STORE ? { step: 'put' } : JSON.parse(String(init.body))
  calls.push(sent)
  const left = replies[sent.step]
  const { status = 200, body } = (left.length > 1 ? left.shift() : left[0]) ?? {}
  return new Response(body === undefined ? null : JSON.stringify(body), { status })
}

const steps = () => calls.map(({ step }) => step)

beforeEach(() => {
  calls.length = 0
  replies = {
    start: [{ body: { id: 'u1', url: STORE, alreadyThere: false } }],
    put: [{}],
    finish: [{ body: { known: true } }]
  }
  vi.stubGlobal('fetch', async (url: string, init: RequestInit) => answer(url, init))
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('uploadBook', () => {
  it('asks where to put a book, puts it there and tells so', async () => {
    const typed = { titleOverride: 'Walk', authorOverride: 'W' }
    expect(await uploadBook(file, typed)).toEqual({ matchedExisting: true })
    expect(calls).toEqual([
      { step: 'start', about: { ...about, checksum: 'abc', size: 4 } },
      { step: 'put' },
      { step: 'finish', about: { ...about, checksum: 'abc', id: 'u1', title: 'Walk', author: 'W' } }
    ])
  })

  it('does not send a book that is there already', async () => {
    replies.start = [{ body: { alreadyThere: true } }]
    replies.finish = [{ body: {} }]
    expect(await uploadBook(file)).toEqual({ matchedExisting: false })
    expect(steps()).toEqual(['start', 'finish'])
  })

  it('sends it after all when it went away in between', async () => {
    replies.start = [{ body: { alreadyThere: true } }, { body: { id: 'u2', url: STORE } }]
    replies.finish = [{ status: 409, body: { error: 'Gone.' } }, { body: { known: false } }]
    await uploadBook(file)
    expect(steps()).toEqual(['start', 'finish', 'start', 'put', 'finish'])
    expect(calls[2]).toMatchObject({ about: { checksum: '' } })
  })

  it('waits when it is too much at once, but not for ever', async () => {
    vi.useFakeTimers()
    replies.start = [{ status: 429 }, ...replies.start]
    const done = uploadBook(file)
    await vi.advanceTimersByTimeAsync(1000)
    expect(await done).toEqual({ matchedExisting: true })

    replies.start = [{ status: 429 }]
    const failed = expect(uploadBook(file)).rejects.toThrow('Upload failed (429)')
    await vi.advanceTimersByTimeAsync(60_000)
    await failed
  })

  it('tells what went wrong', async () => {
    replies.finish = [{ status: 422, body: { error: 'Not a book.' } }]
    await expect(uploadBook(file)).rejects.toThrow('Not a book.')
    replies.put = [{ status: 403 }]
    await expect(uploadBook(file)).rejects.toThrow('Upload to storage failed (403)')
  })

  it('names a file of an unknown kind', async () => {
    await uploadBook(new File(['x'], 'x.epub'))
    expect(calls[0]).toMatchObject({ about: { contentType: 'application/octet-stream' } })
  })
})
