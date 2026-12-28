import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { showDateTime } from '@platform/lib/times'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import { Select } from '@/components/ui/select'
import { formatNumber } from '@/lib/format'
import type { Schemas } from '../lib/api.server'
import { EXPIRY_OPTIONS, expiryOptionLabel } from '../lib/expiry'
import { nameOf } from '../lib/names'
import { DropSuggestion } from './DropSuggestion'

type Feed = Schemas['Subscription']

function interval(hours: number): string {
  if (hours <= 0) return 'cadence unknown'
  return hours < 24 ? `every ~${Math.round(hours)}h` : `every ~${formatNumber(hours / 24)}d`
}

const statsText = ({ items, readRate, interval: hours }: Schemas['Stats']) =>
  `${items} items · ${Math.round(readRate * 100)}% read · ${interval(hours)}`

type FeedStatusProps = { feed: Feed; timeZone: string }

function FeedStatus({ feed: { kind, fetchedAt, lastError }, timeZone }: FeedStatusProps) {
  const letter = kind === 'email'
  if (lastError) {
    return (
      <p className="text-sm font-medium wrap-anywhere">
        {`${letter ? 'Last email failed' : 'Last check failed'}: ${lastError}`}
      </p>
    )
  }
  if (fetchedAt) {
    return (
      <p className="text-sm text-muted">
        {`${letter ? 'Last email received' : 'Last checked'} ${showDateTime(fetchedAt, timeZone)}`}
      </p>
    )
  }
  return (
    <p className="text-sm text-muted">
      {letter ? 'Waiting for the first email.' : 'Not checked yet.'}
    </p>
  )
}

type FeedFormProps = { feed: Feed }

function FeedForm({ feed: { id, title, expiryDays } }: FeedFormProps) {
  const known: number[] = [...EXPIRY_OPTIONS]
  const options = known.includes(expiryDays) ? known : [expiryDays, ...known]
  return (
    <KeepPlaceForm anchor={`feed-${id}`} fields={{ id }} className="space-y-3">
      <Field label="Name" htmlFor={`title-${id}`}>
        <Input id={`title-${id}`} name="title" defaultValue={title} maxLength={500} />
      </Field>
      <Field label="Unread items expire after" htmlFor={`expiry-${id}`}>
        <Select id={`expiry-${id}`} name="expiryDays" defaultValue={expiryDays}>
          {options.map((days) => (
            <option key={days} value={days}>
              {expiryOptionLabel(days)}
            </option>
          ))}
        </Select>
      </Field>
      <Button type="submit" name="intent" value="save">
        Save
      </Button>
    </KeepPlaceForm>
  )
}

interface FeedCardProps {
  feed: Feed
  stats?: Schemas['Stats']
  drop?: Schemas['SuggestedDrop']
  timeZone: string
}

/** A feed the visitor follows, with what can be done about it. */
export function FeedCard({ feed, stats, drop, timeZone }: FeedCardProps) {
  const { id, kind, url } = feed
  return (
    <li id={`feed-${id}`} className="scroll-mt-4">
      <Card className="space-y-2">
        <SectionHeading as="h2">{nameOf(feed)}</SectionHeading>
        {url && <p className="truncate text-sm text-muted">{url}</p>}
        {stats && <p className="text-sm text-muted">{statsText(stats)}</p>}
        <FeedStatus feed={feed} timeZone={timeZone} />
        {drop && <DropSuggestion drop={drop} />}
        {kind !== 'email' && (
          <KeepPlaceForm anchor={`feed-${id}`} fields={{ id }}>
            <Button type="submit" name="intent" value="refresh" variant="secondary">
              Refresh
            </Button>
          </KeepPlaceForm>
        )}
        <details>
          <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium">
            Change…
          </summary>
          <FeedForm feed={feed} />
          <ConfirmDelete
            what="feed"
            note="Its items, bookmarks and filter rules are deleted too."
            fields={{ id }}
          />
        </details>
      </Card>
    </li>
  )
}
