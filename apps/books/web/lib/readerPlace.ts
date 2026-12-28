import type { ReaderFormat } from './readerSettings'
import type { ReaderResume } from './readerPosition'

/** What the page tells the reader. */
export interface ReaderBook {
  format: ReaderFormat
  /** The book's ID in the catalogue, which its pages are read by. */
  book: string
  title: string
  /** Where the file of a PDF is. */
  file?: string
  resume: ReaderResume
  /** Where closing the reader leads. */
  back: string
  /** Where to send how far someone is. */
  position: string
}

/** The element the reader is put in; it holds a ReaderBook. */
export const READER_ID = 'reader'
