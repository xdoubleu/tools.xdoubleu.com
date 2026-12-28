import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { SectionCard } from '@/components/ui/section-card'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { listHref } from '@/lib/listScope'
import type { Schemas } from '../lib/api.server'

type Verdict = Schemas['Verdict']

const KINDS: Record<string, string | undefined> = {
  books: 'Book',
  movies: 'Movie',
  series: 'Series',
  games: 'Game'
}

/** Where it lives in its own app, which is where its owner removes it. */
const hrefOf = ({ app, itemId }: Verdict, shared: boolean) =>
  listHref(`https://${app}.xdoubleu.com/${encodeURIComponent(itemId)}`, shared)

interface VerdictRowProps {
  verdict: Verdict
  shared: boolean
  /** The section to come back to after Keep; without it there is no Keep. */
  keepIn?: string
}

function VerdictRow({ verdict, shared, keepIn }: VerdictRowProps) {
  const { domain, app, itemId, title, reason } = verdict
  const kind = KINDS[domain] ?? domain
  const name = title || kind
  return (
    <GroupedListItem className="justify-between">
      <div className="min-w-0 flex-1 space-y-1">
        {title && <p className="break-words font-medium">{title}</p>}
        <Badge>{kind}</Badge>
        <p className="text-sm">{reason}</p>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <Button asChild variant="secondary">
          <a href={hrefOf(verdict, shared)} aria-label={`Open ${name}`}>
            Open
          </a>
        </Button>
        {keepIn && (
          <KeepPlaceForm
            anchor={keepIn}
            fields={{ app, item: itemId, list: shared ? 'family' : 'mine' }}
          >
            <Button type="submit" variant="secondary" aria-label={`Keep ${name}`}>
              Keep
            </Button>
          </KeepPlaceForm>
        )}
      </div>
    </GroupedListItem>
  )
}

interface VerdictGroupProps {
  title: string
  verdicts: Verdict[]
  shared: boolean
  empty: string
  keepIn?: string
}

function VerdictGroup({ title, verdicts, shared, empty, keepIn }: VerdictGroupProps) {
  return (
    <div className="space-y-2">
      <SectionHeading level="eyebrow">{title}</SectionHeading>
      {verdicts.length === 0 && <EmptyState placement="inline">{empty}</EmptyState>}
      {verdicts.length > 0 && (
        <GroupedList aria-label={title}>
          {verdicts.map((verdict) => (
            <VerdictRow
              key={`${verdict.app}/${verdict.itemId}`}
              verdict={verdict}
              shared={shared}
              keepIn={keepIn}
            />
          ))}
        </GroupedList>
      )}
    </div>
  )
}

interface BacklogSectionProps {
  id: string
  title: string
  description?: string
  verdicts: Verdict[]
  shared?: boolean
}

/** One backlog: what to pick up next, then what to consider dropping. */
export function BacklogSection({
  id,
  title,
  description,
  verdicts,
  shared = false
}: BacklogSectionProps) {
  return (
    <section id={id} className="scroll-mt-4">
      <SectionCard title={title} description={description} contentClassName="space-y-6">
        <VerdictGroup
          title="Up next"
          verdicts={verdicts.filter(({ verdict }) => verdict === 'up_next')}
          shared={shared}
          empty="Nothing picked out yet."
        />
        <VerdictGroup
          title="Consider dropping"
          verdicts={verdicts.filter(
            ({ verdict, kept }) => verdict === 'consider_dropping' && !kept
          )}
          shared={shared}
          empty="Nothing to drop."
          keepIn={id}
        />
      </SectionCard>
    </section>
  )
}
