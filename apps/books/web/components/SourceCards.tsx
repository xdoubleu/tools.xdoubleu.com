import type { ReactNode } from 'react'
import { Card } from '@/components/ui/card'
import { SectionHeading } from '@/components/ui/section-heading'
import { cn } from '@/lib/cn'
import type { Schemas } from '../lib/api.server'
import { canApply, factsOf, sourceLabel } from '../lib/sources'
import { Cover } from './Cover'

type SourceBook = Schemas['SourceBook']
type SourceCardProps = { book: SourceBook; children?: ReactNode }

function SourceCard({ book, children }: SourceCardProps) {
  return (
    <Card className="space-y-3 text-sm">
      <div className="flex items-center gap-3">
        <Cover title={book.title} src={book.coverUrl} size="sm" />
        <SectionHeading level="eyebrow" as="h2">
          {sourceLabel(book.source)}
        </SectionHeading>
      </div>
      <dl className="space-y-2">
        {factsOf(book).map(({ field, label, value }) => {
          const differs = book.differs.includes(field)
          return (
            <div key={field}>
              <dt className="text-xs text-muted">{differs ? `${label} (different)` : label}</dt>
              <dd className={cn('line-clamp-4 break-words', differs && 'font-medium text-warn')}>
                {value}
              </dd>
            </div>
          )
        })}
      </dl>
      {children}
    </Card>
  )
}

interface SourceCardsProps {
  proposal: Schemas['Proposal']
  /** The form that takes over what a site says. */
  apply: (book: SourceBook) => ReactNode
}

/** What we know of a book next to what other sites say. */
export const SourceCards = ({ proposal: { library, sources }, apply }: SourceCardsProps) => (
  <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
    <SourceCard book={library} />
    {sources.map((book) => (
      <SourceCard key={`${book.source}-${book.index}`} book={book}>
        {canApply(book) && apply(book)}
      </SourceCard>
    ))}
  </div>
)
