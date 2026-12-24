import { useState } from 'react'
import type { BacklogVerdict } from '@/lib/gen/taste/v1/taste_pb'
import { useBacklogVerdicts, useKeepBacklogItem } from '../hooks/useTasteBacklog'
import AppSections from '@/components/AppSections'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { FieldError } from '@/components/ui/field-error'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Link } from '@/components/ui/link'
import { SectionCard } from '@/components/ui/section-card'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { listHref } from '@/lib/listScope'

const UP_NEXT = 'up_next'
const CONSIDER_DROPPING = 'consider_dropping'

const DOMAIN_LABELS: Record<string, string> = {
  books: 'Book',
  movies: 'Movie',
  series: 'Series',
  games: 'Game'
}

/** Where the item lives in its own app, which is where the owner removes it. */
function itemHref(v: BacklogVerdict, shared: boolean): string {
  return listHref(`/${v.app}/${encodeURIComponent(v.itemId)}`, shared)
}

type VerdictRowProps = {
  verdict: BacklogVerdict
  shared: boolean
  onKeep?: (v: BacklogVerdict) => Promise<void>
}

function VerdictRow({ verdict, shared, onKeep }: VerdictRowProps) {
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const errorId = `keep-error-${verdict.app}-${verdict.itemId}`
  const label = DOMAIN_LABELS[verdict.domain] ?? verdict.domain

  const keep = async () => {
    if (!onKeep || busy) return
    setBusy(true)
    setFailed(false)
    try {
      await onKeep(verdict)
    } catch {
      setFailed(true)
      setBusy(false)
    }
  }

  return (
    <GroupedListItem className="justify-between">
      <div className="min-w-0 flex-1 space-y-1">
        <Badge>{label}</Badge>
        <p className="text-sm">{verdict.reason}</p>
        {failed && <FieldError id={errorId}>Couldn&apos;t keep this one.</FieldError>}
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <Button variant="secondary" size="sm" asChild>
          <Link href={itemHref(verdict, shared)}>Open</Link>
        </Button>
        {onKeep && (
          <Button
            variant="secondary"
            size="sm"
            aria-describedby={failed ? errorId : undefined}
            disabled={busy}
            onClick={() => void keep()}
          >
            {busy ? 'Keeping…' : 'Keep'}
          </Button>
        )}
      </div>
    </GroupedListItem>
  )
}

type VerdictGroupProps = {
  title: string
  verdicts: BacklogVerdict[]
  shared: boolean
  empty: string
  onKeep?: (v: BacklogVerdict) => Promise<void>
}

function VerdictGroup({ title, verdicts, shared, empty, onKeep }: VerdictGroupProps) {
  return (
    <div className="space-y-2">
      <SectionHeading level="eyebrow">{title}</SectionHeading>
      {verdicts.length === 0 ? (
        <EmptyState placement="inline">{empty}</EmptyState>
      ) : (
        <GroupedList aria-label={title}>
          {verdicts.map((v) => (
            <VerdictRow key={`${v.app}/${v.itemId}`} verdict={v} shared={shared} onKeep={onKeep} />
          ))}
        </GroupedList>
      )}
    </div>
  )
}

type BacklogSectionProps = {
  title: string
  description?: string
  verdicts: BacklogVerdict[]
  shared: boolean
}

/** One app's backlog: what to pick up next, then what to consider dropping. */
function BacklogSection({ title, description, verdicts, shared }: BacklogSectionProps) {
  const keepItem = useKeepBacklogItem(shared)
  const upNext = verdicts.filter((v) => v.verdict === UP_NEXT)
  const dropping = verdicts.filter((v) => v.verdict === CONSIDER_DROPPING && !v.dismissed)

  return (
    <SectionCard title={title} description={description} contentClassName="space-y-6">
      <VerdictGroup
        title="Up next"
        verdicts={upNext}
        shared={shared}
        empty="Nothing picked out yet."
      />
      <VerdictGroup
        title="Consider dropping"
        verdicts={dropping}
        shared={shared}
        empty="Nothing to drop."
        onKeep={(v) => keepItem(v.app, v.itemId)}
      />
    </SectionCard>
  )
}

/** Triage of the books, movies, shared movies and games backlogs; removing stays in each app. */
export default function TasteBacklogClient() {
  const personal = useBacklogVerdicts(false)
  const family = useBacklogVerdicts(true)

  if (personal.error) return <ErrorState what="the backlog" placement="page" />
  if (!personal.data) return <LoadingState label="backlog" placement="page" />

  const own = personal.data.verdicts
  const byApp = (app: string) => own.filter((v) => v.app === app)

  return (
    <div className="space-y-6">
      <AppSections app="taste" />
      <BacklogSection title="Books" verdicts={byApp('books')} shared={false} />
      <BacklogSection title="Movies & series" verdicts={byApp('movies')} shared={false} />
      {family.data && (
        <BacklogSection
          title="Family movies & series"
          description="The shared list, read as one person."
          verdicts={family.data.verdicts.filter((v) => v.app === 'movies')}
          shared
        />
      )}
      <BacklogSection title="Games" verdicts={byApp('games')} shared={false} />
    </div>
  )
}
