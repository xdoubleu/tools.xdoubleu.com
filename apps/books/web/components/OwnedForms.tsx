import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { SectionHeading } from '@/components/ui/section-heading'
import type { Schemas } from '../lib/api.server'
import type { Book } from '../lib/library'

const STATES = {
  converting: 'Being prepared for the Kobo…',
  ready: 'Ready to sync',
  failed: 'Preparing it failed'
}

interface OwnedFormsProps {
  entry: Book
  /** How far the book is for the Kobo; nothing without a file. */
  kepub?: Schemas['Kepub']
}

/** What someone has of the book, and whether it goes to their Kobo. */
export function OwnedForms({ entry: { book, tags }, kepub }: OwnedFormsProps) {
  const printed = tags.includes('own-physical')
  const digital = tags.includes('own-digital')
  const store = tags.includes('own-bol')
  const synced = tags.includes('kobo-sync')
  const readable = Boolean(kepub?.hasEpub || kepub?.hasPdf)
  return (
    <section id="owned" className="scroll-mt-4 space-y-2">
      <SectionHeading level="eyebrow" as="h2">
        You have
      </SectionHeading>
      <div className="flex flex-wrap items-center gap-2">
        {digital && <Badge variant="secondary">Digital</Badge>}
        {store && <Badge variant="secondary">From the Kobo store</Badge>}
        <KeepPlaceForm anchor="owned" fields={{ book: book.id, tag: 'own-physical' }}>
          <Button
            type="submit"
            name="intent"
            value={printed ? 'untag' : 'tag'}
            variant="secondary"
            aria-pressed={printed}
          >
            {printed ? '✓ Printed' : 'Printed'}
          </Button>
        </KeepPlaceForm>
        {(readable || synced) && (
          <KeepPlaceForm anchor="owned" fields={{ book: book.id }}>
            <Button
              type="submit"
              name="intent"
              value={synced ? 'kobo-off' : 'kobo-on'}
              variant="secondary"
              aria-pressed={synced}
            >
              {synced ? '✓ On your Kobo' : 'Send to Kobo'}
            </Button>
          </KeepPlaceForm>
        )}
      </div>
      {synced && kepub?.status && <p className="text-sm text-muted">{STATES[kepub.status]}</p>}
      {synced && kepub?.status === 'failed' && (
        <KeepPlaceForm anchor="owned" fields={{ intent: 'convert', book: book.id }}>
          <Button type="submit" variant="secondary" size="sm">
            Try again
          </Button>
        </KeepPlaceForm>
      )}
    </section>
  )
}
