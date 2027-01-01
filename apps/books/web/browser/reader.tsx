import { lazy, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import { LoadingState } from '@/components/ui/states'
import { cachedPdf, keepBook } from '../lib/offlineBooks'
import { savedResume, savePositions } from '../lib/positionSaver'
import { READER_ID, type ReaderBook } from '../lib/readerPlace'

// Each reader is a part of its own: a book needs one of them.
const EpubReader = lazy(() => import('../components/reader/ReadiumBookReader'))
const PdfReader = lazy(() => import('../components/reader/PdfBookReader'))

const place = document.getElementById(READER_ID)

function mount() {
  if (!place) return
  // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion -- our own page wrote it
  const book = JSON.parse(place.dataset.book ?? '') as ReaderBook
  const local = savedResume(book.book)
  const initialPosition = local ? { ...book.resume, ...local } : book.resume
  const { save, flush } = savePositions(book.position, book.book)
  const shared = {
    title: book.title,
    initialPosition,
    onRelocate: save,
    onClose: () => {
      flush()
      location.assign(book.back)
    }
  }
  const entryId = book.back.replace(/^\//, '')
  // Opening a book keeps it on this device, so it is there again without a connection.
  void keepBook({
    bookId: book.book,
    entryId,
    title: book.title,
    format: book.format,
    file: book.file
  }).catch(() => undefined)
  const show = (file?: Blob) => {
    const source = book.format === 'pdf' ? (file ?? book.file) : undefined
    createRoot(place).render(
      <Suspense fallback={<LoadingState label="book" placement="page" />}>
        {book.format === 'pdf' && source ? (
          <PdfReader {...shared} file={source} />
        ) : (
          <EpubReader {...shared} bookId={book.book} pages={`/pages/${book.book}/`} />
        )}
      </Suspense>
    )
  }
  if (book.format === 'pdf' && book.file) {
    void cachedPdf(book.book)
      .then((file) => show(file))
      .catch(() => show())
  } else {
    show()
  }
}

if (document.documentElement.dataset.hydrated === 'true') mount()
else addEventListener('rr-hydrated', mount, { once: true })
