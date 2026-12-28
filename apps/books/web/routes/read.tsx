import { useLoaderData, type HeadersArgs, type LoaderFunctionArgs } from 'react-router'
import { answered } from '@platform/lib/api.server'
import { Button } from '@/components/ui/button'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import script from '../browser/reader.tsx?worker&url'
import { booksApi, loadBook, refuse } from '../lib/api.server'
import { allowing, FILE_STORE } from '../lib/contentSecurity'
import { READER_ID, type ReaderBook } from '../lib/readerPlace'
import { resumeFromState } from '../lib/readerPosition'
import { pickReaderFormat } from '../lib/readerSettings'

/** The reader shows an EPUB in frames it makes itself, and gets a PDF from the store. */
export const headers = ({ parentHeaders }: HeadersArgs) =>
  allowing(parentHeaders, {
    'style-src': ['blob:'],
    'font-src': ['blob:', 'data:'],
    'img-src': ['blob:'],
    'frame-src': ['blob:'],
    'connect-src': [FILE_STORE],
    // Safari holds the frames to this too.
    'frame-ancestors': ["'self'"]
  })

export async function loader(visit: LoaderFunctionArgs) {
  const { entry } = await loadBook(visit, visit.params.id)
  const { id, title } = entry.book
  const api = booksApi(visit)
  const params = { path: { id } }
  const { reading } = answered(visit, await api.GET('/books/library/{id}/reading', { params }))
  const { href = '', offset = 0, page = 0 } = reading?.position ?? {}
  const resume = resumeFromState(
    reading && { percent: reading.percent, position: { href, offset, page } }
  )
  // A page of the PDF that the EPUB can't show opens the PDF.
  const onlyInPdf = resume.position !== undefined && 'page' in resume.position && !resume.alsoAt
  const asked = new URL(visit.request.url).searchParams.get('format')
  const format = pickReaderFormat(entry.formats, asked ?? (onlyInPdf ? 'pdf' : null))
  if (!format) return refuse(404)
  const file =
    format === 'pdf'
      ? answered(
          visit,
          await api.GET('/books/library/{id}/file', { params: { ...params, query: { format } } })
        ).url
      : undefined
  const back = `/${entry.id}`
  const book: ReaderBook = {
    format,
    book: id,
    title,
    file,
    resume,
    back,
    position: `${back}/position`
  }
  return { book }
}

/** Only the reader, over the whole screen; it needs a script, so without one the file is offered. */
export default function ReadPage() {
  const { book } = useLoaderData<typeof loader>()
  const { title, back, format } = book
  return (
    <>
      <title>{title}</title>
      <div id={READER_ID} data-book={JSON.stringify(book)}>
        <noscript>
          <PageContainer size="centered">
            <PageHeader title={title} description="Reading here needs JavaScript." />
            <div className="flex flex-wrap gap-2">
              <Button asChild>
                <a href={`${back}/file?format=${format}`}>{`Download ${format.toUpperCase()}`}</a>
              </Button>
              <Button asChild variant="secondary">
                <a href={back}>Back to the book</a>
              </Button>
            </div>
          </PageContainer>
        </noscript>
      </div>
      <script type="module" src={script} />
    </>
  )
}
