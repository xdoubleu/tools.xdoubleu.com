import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import { RemoveButton } from '@/components/ui/remove-button'
import type { Schemas } from '../lib/api.server'
import { MAX_LABEL, pairLabel, planHref } from '../lib/plan'

type Commute = Schemas['Commute']
type Station = Schemas['Station']

export const isSaved = (commutes: Commute[], from: Station, to: Station) =>
  commutes.some((c) => c.origin.id === from.id && c.destination.id === to.id)

type PairFieldsProps = { from: Station; to: Station }

function PairFields({ from, to }: PairFieldsProps) {
  return (
    <>
      <Input type="hidden" name="origin" value={from.id} />
      <Input type="hidden" name="destination" value={to.id} />
    </>
  )
}

/** Saves the searched pair; without a name of its own it is called after the stations. */
export function SaveCommuteForm({ from, to }: PairFieldsProps) {
  return (
    <form method="post" className="flex gap-2">
      <PairFields from={from} to={to} />
      <Input
        name="label"
        maxLength={MAX_LABEL}
        placeholder={pairLabel(from, to)}
        aria-label="Name of the commute"
        className="min-w-0 flex-1"
      />
      <Button type="submit" variant="secondary" className="shrink-0" name="intent" value="save">
        Save commute
      </Button>
    </form>
  )
}

type CommuteListProps = { commutes: Commute[] }

/** The saved commutes: one tap plans it for now, another saves the way back. */
export function CommuteList({ commutes }: CommuteListProps) {
  return (
    <GroupedList aria-label="Saved commutes">
      {commutes.map(({ id, label, origin, destination }) => (
        <GroupedListItem key={id} className="flex-nowrap gap-2 py-1">
          <Link
            href={planHref({ from: origin.id, to: destination.id })}
            className="flex min-h-11 min-w-0 flex-1 flex-col justify-center py-2"
          >
            <span className="break-words font-medium">{label}</span>
            {label !== pairLabel(origin, destination) && (
              <span className="break-words text-sm text-subtle">
                {pairLabel(origin, destination)}
              </span>
            )}
          </Link>
          {!isSaved(commutes, destination, origin) && (
            <form method="post">
              <PairFields from={destination} to={origin} />
              <Button
                type="submit"
                variant="secondary"
                size="icon"
                name="intent"
                value="save"
                aria-label={`Save the reverse of ${label}`}
              >
                ⇄
              </Button>
            </form>
          )}
          <form method="post">
            <Input type="hidden" name="id" value={id} />
            <RemoveButton
              type="submit"
              name="intent"
              value="delete"
              aria-label={`Delete ${label}`}
            />
          </form>
        </GroupedListItem>
      ))}
    </GroupedList>
  )
}
