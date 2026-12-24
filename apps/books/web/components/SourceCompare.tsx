import { useId, useState } from 'react'
import type { SourceBook, ResyncProposal } from '@/lib/gen/books/v1/catalog_pb'
import { Artwork } from '@/components/ui/artwork'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { SectionHeading } from '@/components/ui/section-heading'
import { Field } from '@/components/ui/field'
import { cn } from '@/lib/cn'
import { Input } from '@/components/ui/input'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'

export const SOURCE_LABELS: Record<string, string> = {
  '': 'Keep library',
  unicat: 'UniCat',
  hardcover: 'Hardcover',
  wikidata: 'Wikidata'
}

// Wikidata only supplies a series, so it is shown but can't be applied.
const READ_ONLY_SOURCES = ['wikidata']

// cover_url renders as the card's Artwork.
const FIELDS = ['title', 'authors', 'description', 'page_count', 'isbn13', 'series']

function fieldValue(s: SourceBook, field: string): string {
  switch (field) {
    case 'title':
      return s.title
    case 'authors':
      return s.authors.join(', ')
    case 'description':
      return s.description
    case 'page_count':
      return s.pageCount ? String(s.pageCount) : ''
    case 'isbn13':
      return s.isbn13
    case 'series':
      return s.seriesName
        ? s.seriesPosition !== undefined
          ? `${s.seriesName} #${s.seriesPosition}`
          : s.seriesName
        : ''
    default:
      return ''
  }
}

type SourceCardProps = { label: string; source: SourceBook }

// Highlights fields differing from the library row.
function SourceCard({ label, source }: SourceCardProps) {
  return (
    <Card variant="inset" className="text-sm">
      <div className="mb-2 flex items-center gap-2">
        <Artwork
          src={source.coverUrl}
          title={source.title}
          alt={source.title}
          initials={2}
          size="sm"
        />
        <SectionHeading level="eyebrow" as="h4">
          {label}
        </SectionHeading>
      </div>
      <ul className="space-y-1">
        {FIELDS.map((field) => {
          const value = fieldValue(source, field)
          const differs = source.differs.includes(field)
          return (
            <li key={field} className="flex items-start justify-between gap-2">
              <span className="shrink-0 text-xs text-muted">{field.replace('_', ' ')}</span>
              <span
                className={cn(
                  'min-w-0 break-words text-right',
                  differs ? 'font-medium text-fg' : 'text-muted'
                )}
              >
                {value || <span className="italic text-muted">none</span>}
              </span>
            </li>
          )
        })}
      </ul>
    </Card>
  )
}

interface SourceCompareProps {
  proposal: ResyncProposal
  onApply: (source: string, index: number) => Promise<void>
  applyLabel: (choice: string) => string
  // Shows editable search terms to re-run the live search.
  onSearch?: (title: string, author: string) => void
}

// Encodes (source, index) as one RadioGroup value; "" means keep library.
function choiceValue(source: string, index: number): string {
  return source === '' ? '' : `${source}:${index}`
}

type ParseChoiceResult = { source: string; index: number }

function parseChoice(value: string): ParseChoiceResult {
  if (value === '') return { source: '', index: 0 }
  const sepIndex = value.lastIndexOf(':')
  return { source: value.slice(0, sepIndex), index: Number(value.slice(sepIndex + 1)) }
}

type SearchOverrideFormProps = {
  proposal: ResyncProposal
  onSearch: (title: string, author: string) => void
}

function SearchOverrideForm({ proposal, onSearch }: SearchOverrideFormProps) {
  const [title, setTitle] = useState(proposal.library?.title ?? '')
  const [author, setAuthor] = useState(proposal.library?.authors[0] ?? '')
  const id = useId()

  return (
    <div className="mb-3 flex flex-wrap items-end gap-2">
      <Field label="Search title" htmlFor={`${id}-title`} className="flex-1 basis-40">
        <Input
          id={`${id}-title`}
          type="search"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="Title"
        />
      </Field>
      <Field label="Search author" htmlFor={`${id}-author`} className="flex-1 basis-40">
        <Input
          id={`${id}-author`}
          type="search"
          value={author}
          onChange={(e) => setAuthor(e.target.value)}
          placeholder="Author"
        />
      </Field>
      <Button variant="secondary" size="sm" onClick={() => onSearch(title, author)}>
        Search with these terms
      </Button>
    </div>
  )
}

// One book's library row versus its source candidates, with a picker and
// apply. Shared by the resync wizard and the book page's sync control.
export default function SourceCompare({
  proposal,
  onApply,
  applyLabel,
  onSearch
}: SourceCompareProps) {
  const [choice, setChoice] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // Usually one candidate per source; an override search can return up to 5.
  const groups = new Map<string, SourceBook[]>()
  for (const s of proposal.sources) {
    groups.set(s.source, [...(groups.get(s.source) ?? []), s])
  }

  async function handleApply() {
    setBusy(true)
    setError(null)
    try {
      const { source, index } = parseChoice(choice)
      await onApply(source, index)
      setChoice('')
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to apply.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <p className="mb-3 min-w-0 break-words text-lg font-semibold text-fg">
        {proposal.library?.title || '(untitled)'}
        {proposal.library && proposal.library.authors.length > 0 && (
          <span className="ml-2 text-sm font-normal text-muted">
            {proposal.library.authors.join(', ')}
          </span>
        )}
      </p>

      {onSearch && <SearchOverrideForm proposal={proposal} onSearch={onSearch} />}

      {proposal.sources.length === 0 ? (
        <Card variant="inset" className="text-sm text-muted">
          No configured source (UniCat, Hardcover) has this book. Consider adding a new source, or
          dismiss if this is expected.
        </Card>
      ) : (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {proposal.library && <SourceCard label="Library" source={proposal.library} />}
          {Array.from(groups.entries()).map(([source, candidates]) =>
            candidates.length === 1 ? (
              <SourceCard
                key={source}
                label={SOURCE_LABELS[source] ?? source}
                source={candidates[0]}
              />
            ) : (
              <div key={source} className="sm:col-span-2">
                <SectionHeading level="eyebrow" as="h4" className="mb-2">
                  {SOURCE_LABELS[source] ?? source} ({candidates.length} candidates)
                </SectionHeading>
                <div className="grid grid-cols-1 max-h-80 gap-3 overflow-y-auto sm:grid-cols-2">
                  {candidates.map((s) => (
                    <SourceCard key={s.index} label={`Candidate ${s.index + 1}`} source={s} />
                  ))}
                </div>
              </div>
            )
          )}
        </div>
      )}

      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <RadioGroup name="source-compare" value={choice} onChange={setChoice}>
          <RadioGroupItem value="" label="Keep library" />
          {Array.from(groups.entries()).flatMap(([source, candidates]) =>
            (READ_ONLY_SOURCES.includes(source) ? [] : candidates).map((s) => (
              <RadioGroupItem
                key={choiceValue(source, s.index)}
                value={choiceValue(source, s.index)}
                label={
                  candidates.length === 1
                    ? (SOURCE_LABELS[source] ?? source)
                    : `${SOURCE_LABELS[source] ?? source} #${s.index + 1}`
                }
              />
            ))
          )}
        </RadioGroup>
        <span className="flex items-center gap-2">
          {error && (
            <span className="text-xs text-danger" role="alert">
              {error}
            </span>
          )}
          <Button variant="default" disabled={busy} onClick={() => void handleApply()}>
            {busy ? 'Applying…' : applyLabel(choice)}
          </Button>
        </span>
      </div>
    </div>
  )
}
