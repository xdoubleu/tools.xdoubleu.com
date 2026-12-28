import { lazy, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import { LoadingState } from '@/components/ui/states'
import { savePositions } from '../lib/positionSaver'
import { READER_ID, type ReaderBook } from '../lib/readerPlace'

// Each reader is a part of its own: a book needs one of them.
const EpubReader = lazy(() => import('../components/reader/ReadiumBookReader'))
const PdfReader = lazy(() => import('../components/reader/PdfBookReader'))

const place = document.getElementById(READER_ID)

if (place) {
  // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion -- our own page wrote it
  const book = JSON.parse(place.dataset.book ?? '') as ReaderBook
  const { save, flush } = savePositions(book.position)
  const shared = {
    title: book.title,
    initialPosition: book.resume,
    onRelocate: save,
    onClose: () => {
      flush()
      location.assign(book.back)
    }
  }
  createRoot(place).render(
    <Suspense fallback={<LoadingState label="book" placement="page" />}>
      {book.format === 'pdf' && book.file ? (
        <PdfReader {...shared} file={book.file} />
      ) : (
        <EpubReader {...shared} bookId={book.book} pages={`/pages/${book.book}/`} />
      )}
    </Suspense>
  )
}
