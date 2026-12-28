import { SectionHeading } from '@/components/ui/section-heading'
import { formatDate } from '@/lib/dates'
import type { Book } from '../lib/library'
import { plural } from '../lib/volumes'

/** What to read it on, from how many figures it has. */
function suggestion({ readSuggestion, formats }: Book): string | undefined {
  if (!readSuggestion) return undefined
  const { format, figures, pages } = readSuggestion
  const pdf = formats.includes('pdf')
  const best = format === 'pdf' ? `iPad/laptop${pdf ? ' (PDF)' : ''}` : 'phone/Kobo (EPUB)'
  return `${best}: ${plural(figures, 'figure')} in ${pdf ? '' : '~'}${plural(pages, 'page')}`
}

type BookFactsProps = { entry: Book }

export function BookFacts({ entry }: BookFactsProps) {
  const { book, formats, addedAt } = entry
  const facts = [
    { name: 'ISBN', value: book.isbn13 },
    { name: 'Pages', value: book.pageCount },
    { name: 'Files', value: formats.map((format) => format.toUpperCase()).join(', ') },
    { name: 'Best on', value: suggestion(entry) },
    { name: 'Added', value: formatDate(addedAt) }
  ].filter(({ value }) => value)
  return (
    <section className="space-y-2">
      <SectionHeading level="eyebrow" as="h2">
        Details
      </SectionHeading>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
        {facts.map(({ name, value }) => (
          <div key={name} className="contents">
            <dt className="text-muted">{name}</dt>
            <dd className="min-w-0 break-words">{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
