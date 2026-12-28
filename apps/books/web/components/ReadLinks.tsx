import { Button } from '@/components/ui/button'
import type { Book } from '../lib/library'
import { readerFormats } from '../lib/readerSettings'

type ReadLinksProps = { entry: Book }

/** Opens the book: in the reader, as an article, at its source, or as a file. */
export function ReadLinks({ entry: { id, book, formats } }: ReadLinksProps) {
  const readable = readerFormats(formats)
  const [only] = readable
  return (
    <div className="flex flex-wrap items-center gap-2">
      {readable.map((format) => (
        <Button key={format} asChild variant={format === only ? 'default' : 'secondary'}>
          <a href={`/${id}/read?format=${format}`}>
            {readable.length > 1 ? `Read ${format.toUpperCase()}` : 'Read'}
          </a>
        </Button>
      ))}
      {book.hasContent && (
        <Button asChild>
          <a href={`/${id}/article`}>Read article</a>
        </Button>
      )}
      {book.sourceUrl && (
        <Button asChild variant="link">
          <a href={book.sourceUrl} target="_blank" rel="noopener noreferrer">
            Open original ↗
          </a>
        </Button>
      )}
      {formats.map((format) => (
        <Button key={format} asChild variant="link">
          <a href={`/${id}/file?format=${format}`}>{`Download ${format.toUpperCase()}`}</a>
        </Button>
      ))}
    </div>
  )
}
