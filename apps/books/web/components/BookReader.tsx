import { useEffect, useState, type ReactNode } from 'react'
import { LoadingState } from '@/components/ui/states'
import { cachedPdf, keepBook } from '../lib/offlineBooks'
import { savedResume, savePositions } from '../lib/positionSaver'
import type { ReaderBook } from '../lib/readerPlace'

interface BookReaderProps {
  book: ReaderBook
}

/** Mounts the reader after hydration; the browsers' book engines stay out of the page bundle. */
export function BookReader({ book }: BookReaderProps) {
  const [view, setView] = useState<ReactNode>(null)
  const [loading, setLoading] = useState(false)

  useEffect(() => {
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
    async function load() {
      setLoading(true)
      try {
        if (book.format === 'pdf' && book.file) {
          const file = await cachedPdf(book.book).catch(() => undefined)
          const { default: PdfReader } = await import('./reader/PdfBookReader')
          setView(<PdfReader {...shared} file={file ?? book.file} />)
        } else {
          const { default: EpubReader } = await import('./reader/ReadiumBookReader')
          setView(<EpubReader {...shared} bookId={book.book} pages={`/pages/${book.book}/`} />)
        }
      } catch {
        setLoading(false)
      }
    }
    void load()
  }, [book])

  if (loading && view === null) return <LoadingState label="book" placement="page" />
  return <>{view}</>
}
