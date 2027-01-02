import { render, screen } from '@testing-library/react'
import { BookReader } from './BookReader'
import { cachedPdf, keepBook } from '../lib/offlineBooks'
import { savedResume } from '../lib/positionSaver'
import type { ReaderBook } from '../lib/readerPlace'

interface EpubProps {
  bookId: string
  title: string
}

interface PdfProps {
  file: Blob | string
  title: string
}

vi.mock('./reader/ReadiumBookReader', () => ({
  default: (props: EpubProps) => <div data-testid="epub">{`${props.title} ${props.bookId}`}</div>
}))
vi.mock('./reader/PdfBookReader', () => ({
  default: (props: PdfProps) => (
    <div data-testid="pdf">{`${props.title} ${String(props.file)}`}</div>
  )
}))
vi.mock('../lib/offlineBooks', () => ({
  cachedPdf: vi.fn(),
  keepBook: vi.fn(async () => undefined)
}))
vi.mock('../lib/positionSaver', () => ({
  savedResume: vi.fn(() => undefined),
  savePositions: vi.fn(() => ({ save: vi.fn(), flush: vi.fn() }))
}))

const book: ReaderBook = {
  format: 'epub',
  book: 'c-tombs',
  title: 'The Tombs of Atuan',
  resume: { position: { href: 'c1.xhtml', offset: 0 }, percent: 40 },
  back: '/e-tombs',
  position: '/e-tombs/position'
}

beforeEach(() => {
  vi.mocked(cachedPdf).mockReset()
  vi.mocked(keepBook).mockClear()
})

describe('BookReader', () => {
  it('mounts the EPUB reader and keeps the book offline', async () => {
    vi.mocked(keepBook).mockRejectedValueOnce(new Error('full'))
    vi.mocked(savedResume).mockReturnValueOnce({
      position: { href: 'c2.xhtml', offset: 2 },
      percent: 50
    })
    render(<BookReader book={book} />)
    expect(await screen.findByTestId('epub')).toHaveTextContent('The Tombs of Atuan c-tombs')
    expect(keepBook).toHaveBeenCalledWith({
      bookId: 'c-tombs',
      entryId: 'e-tombs',
      title: 'The Tombs of Atuan',
      format: 'epub',
      file: undefined
    })
  })

  it('uses the cached PDF when there is one, and the URL otherwise', async () => {
    const blob = new Blob(['pdf'])
    vi.mocked(cachedPdf).mockResolvedValue(blob)
    render(
      <BookReader
        book={{
          ...book,
          format: 'pdf',
          file: 'https://x.r2.cloudflarestorage.com/f'
        }}
      />
    )
    expect(await screen.findByTestId('pdf')).toHaveTextContent('The Tombs of Atuan [object Blob]')

    vi.mocked(cachedPdf).mockRejectedValue(new Error('none'))
    render(
      <BookReader
        book={{
          ...book,
          format: 'pdf',
          file: 'https://x.r2.cloudflarestorage.com/other'
        }}
      />
    )
    expect(
      await screen.findByText('The Tombs of Atuan https://x.r2.cloudflarestorage.com/other')
    ).toBeInTheDocument()

    render(<BookReader book={{ ...book, format: 'pdf', file: undefined }} />)
    expect(await screen.findByText('The Tombs of Atuan c-tombs')).toBeInTheDocument()
  })
})
