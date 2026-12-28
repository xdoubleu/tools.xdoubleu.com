import { act, screen } from '@testing-library/react'
import type { ReaderLocation, ReaderResume } from '../lib/readerPosition'

type Shown = {
  title: string
  bookId?: string
  file?: string
  initialPosition: ReaderResume
  onRelocate: (location: ReaderLocation) => void
  onClose: () => void
}

const { shown, save, flush, savePositions } = vi.hoisted(() => {
  const saver = { save: vi.fn(), flush: vi.fn() }
  return { ...saver, shown: vi.fn(), savePositions: vi.fn(() => saver) }
})

vi.mock('../lib/positionSaver', () => ({ savePositions }))
vi.mock('../components/reader/ReadiumBookReader', () => ({
  default: (props: Shown) => {
    shown(props)
    return <p>EPUB reader</p>
  }
}))
vi.mock('../components/reader/PdfBookReader', () => ({
  default: (props: Shown) => {
    shown(props)
    return <p>PDF reader</p>
  }
}))
vi.mock('../components/ConnectKobo', () => ({ default: () => <p>Kobo</p> }))
vi.mock('../components/BulkBookUploader', () => ({ default: () => <p>Uploader</p> }))

const book = {
  book: 'c1',
  title: 'Walk',
  resume: { percent: 3 },
  back: '#closed',
  position: '/e1/p'
}

function put(id: string, about?: unknown) {
  const place = document.createElement('div')
  place.id = id
  if (about) place.dataset.book = JSON.stringify(about)
  document.body.replaceChildren(place)
}

beforeEach(() => {
  vi.resetModules()
  shown.mockClear()
})

describe('the script of the reader', () => {
  it('opens an EPUB, saves where someone is, and leads back', async () => {
    put('reader', { ...book, format: 'epub' })
    await act(() => import('./reader'))
    expect(await screen.findByText('EPUB reader')).toBeInTheDocument()
    expect(savePositions).toHaveBeenCalledWith('/e1/p')

    const [props] = shown.mock.calls[0]
    expect(props).toMatchObject({
      bookId: 'c1',
      pages: '/pages/c1/',
      title: 'Walk',
      initialPosition: { percent: 3 }
    })
    props.onRelocate({ fraction: 0.5, section: 1 })
    expect(save).toHaveBeenCalledWith({ fraction: 0.5, section: 1 })
    props.onClose()
    expect(flush).toHaveBeenCalled()
    expect(window.location.hash).toBe('#closed')
  })

  it('opens a PDF from its address', async () => {
    put('reader', { ...book, format: 'pdf', file: 'https://store.example/f' })
    await act(() => import('./reader'))
    expect(await screen.findByText('PDF reader')).toBeInTheDocument()
    expect(shown.mock.calls[0][0]).toMatchObject({ file: 'https://store.example/f' })
  })

  it('does nothing on another page', async () => {
    put('other')
    await import('./reader')
    expect(shown).not.toHaveBeenCalled()
  })
})

describe('the script of connecting a Kobo', () => {
  it('puts it in its place, if there is one', async () => {
    put('other')
    await import('./kobo')
    expect(screen.queryByText('Kobo')).toBeNull()
    vi.resetModules()
    put('connect-kobo')
    await act(() => import('./kobo'))
    expect(await screen.findByText('Kobo')).toBeInTheDocument()
  })
})

describe('the script of the uploader', () => {
  it('puts it in its place, if there is one', async () => {
    put('other')
    await import('./upload')
    expect(screen.queryByText('Uploader')).toBeNull()
    vi.resetModules()
    put('upload-books')
    await act(() => import('./upload'))
    expect(await screen.findByText('Uploader')).toBeInTheDocument()
  })
})
