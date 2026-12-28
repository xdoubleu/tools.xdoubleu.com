import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import type { Schemas } from '../lib/api.server'
import { Unfold } from './Unfold'

type ContinueHintProps = { reading?: Schemas['Reading']; book: string }

/** Where the Kobo or the reader left off, as a page to find in the printed copy. */
export function ContinueHint({ reading, book }: ContinueHintProps) {
  const { source, physicalPage: page, physicalExcerpt } = reading ?? {}
  if (!page || source === 'physical') return null
  return (
    <Alert tone="info" className="space-y-2">
      <p className="font-semibold">{`Continue on page ~${page}`}</p>
      {physicalExcerpt && <p className="italic">{`“${physicalExcerpt}”`}</p>}
      <KeepPlaceForm
        anchor="progress"
        fields={{ intent: 'progress', book, mode: 'pages', amount: page }}
      >
        <Button type="submit" variant="secondary" size="sm">
          {`Use page ${page}`}
        </Button>
      </KeepPlaceForm>
    </Alert>
  )
}

const valueOf = ({ href = '', offset = 0 }: Schemas['Position']) => `${href}#${offset}`

type ChaptersProps = { copy: Schemas['Copy'] }

/** The chapters that are pinned to a page, and room for one more. */
function Chapters({ copy: { anchors, chapters } }: ChaptersProps) {
  // A part and its first chapter can start at the same place.
  const starts = new Map(chapters.map(({ position, title }) => [valueOf(position), title]))
  for (const anchor of anchors) {
    if (!starts.has(valueOf(anchor))) starts.set(valueOf(anchor), anchor.href)
  }
  const rows = [...anchors.map((one) => ({ value: valueOf(one), page: one.page })), { value: '' }]
  return rows.map(({ value, ...pinned }, i) => {
    const page = 'page' in pinned ? pinned.page : undefined
    return (
      <div key={i} className="flex items-end gap-2">
        <Field label="Chapter" htmlFor={`chapter-${i}`} className="min-w-0 flex-1">
          <Select id={`chapter-${i}`} name="anchor-chapter" defaultValue={value}>
            <option value="">None</option>
            {[...starts].map(([start, title]) => (
              <option key={start} value={start}>
                {title}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Page" htmlFor={`chapter-page-${i}`} className="w-24 shrink-0">
          <Input
            id={`chapter-page-${i}`}
            name="anchor-page"
            type="number"
            inputMode="numeric"
            min={1}
            defaultValue={page}
          />
        </Field>
      </div>
    )
  })
}

type CopyFormProps = { copy: Schemas['Copy']; book: string }

/** What lines someone's printed copy up with the ebook, so both know where they are. */
export function CopyForm({ copy, book }: CopyFormProps) {
  const { pageCount, textStartPage, hasPrintPages, chapters, anchors } = copy
  return (
    <Unfold title="About your printed copy">
      <KeepPlaceForm anchor="progress" fields={{ intent: 'copy', book }} className="space-y-3">
        <div className="grid grid-cols-2 gap-3">
          <Field label="Pages in your copy" htmlFor="copy-pages">
            <Input
              id="copy-pages"
              name="pages"
              type="number"
              inputMode="numeric"
              min={0}
              defaultValue={pageCount}
            />
          </Field>
          {!hasPrintPages && (
            <Field label="Text starts on page" htmlFor="copy-start">
              <Input
                id="copy-start"
                name="text-start"
                type="number"
                inputMode="numeric"
                min={0}
                defaultValue={textStartPage ?? 1}
              />
            </Field>
          )}
        </div>
        <p className="text-sm text-muted">
          {hasPrintPages
            ? 'This ebook has the page numbers of the printed edition, so pages match exactly.'
            : 'Say on which page chapters start to line up your copy more closely. Save to get room for one more.'}
        </p>
        {!hasPrintPages && chapters.length + anchors.length > 0 && <Chapters copy={copy} />}
        <Button type="submit" variant="secondary">
          Save
        </Button>
      </KeepPlaceForm>
    </Unfold>
  )
}
