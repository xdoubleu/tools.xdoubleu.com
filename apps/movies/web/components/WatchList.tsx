import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { Schemas } from '../lib/api.server'
import { watchDay } from '../lib/watches'
import { LiveForm } from '@platform/components/LiveForm'

interface WatchListProps {
  /** The part of the page the watches are in. */
  anchor: string
  watches: Schemas['Watch'][]
  /** Of a series; a movie has its watches itself. */
  season?: number
  timeZone: string
}

/** Saves a watch date that changed, when its form has the Save button. */
export function saveWatchDate(input: HTMLInputElement) {
  const form = input.form
  const save = form?.querySelector<HTMLButtonElement>('button[value="edit-watch"]')
  if (form && save) form.requestSubmit(save)
}

/** The times something was watched, to change, remove and add; an empty date is unknown. */
export function WatchList({ anchor, watches, season, timeZone }: WatchListProps) {
  const fields: Record<string, number> = season === undefined ? {} : { season }
  return (
    <div className="space-y-2">
      <ul className="space-y-2">
        {watches.map((watch, index) => (
          <li key={`${index}-${watch.at ?? ''}`}>
            <LiveForm
              fields={{ ...fields, index, anchor }}
              className="flex flex-wrap items-center gap-2"
            >
              <Input
                type="date"
                name="day"
                aria-label={`Watch ${index + 1} date`}
                defaultValue={watchDay(watch, timeZone)}
                onChange={(event) => saveWatchDate(event.currentTarget)}
                className="w-full sm:w-44"
              />
              {!watch.at && <span className="text-sm text-muted">Date unknown</span>}
              <Button type="submit" name="intent" value="edit-watch" variant="secondary">
                Save
              </Button>
              <Button type="submit" name="intent" value="remove-watch" variant="ghost">
                Remove
              </Button>
            </LiveForm>
          </li>
        ))}
      </ul>
      <LiveForm fields={{ ...fields, anchor }} className="flex flex-wrap gap-2">
        <Button type="submit" name="intent" value="watched-today" variant="secondary">
          Watched today
        </Button>
        <Button type="submit" name="intent" value="add-watch" variant="secondary">
          Add unknown date
        </Button>
      </LiveForm>
    </div>
  )
}
