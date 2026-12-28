import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import type { Schemas } from '../lib/api.server'

const SLOTS = [
  ['breakfast', 'Hide breakfast'],
  ['noon', 'Hide noon'],
  ['evening', 'Hide evening']
] as const

type Props = {
  plan: string
  calendar: Schemas['Calendar']
  url: string
  open: boolean
}

/** The link a calendar app follows to show the plan, and what it shows. */
export function CalendarLink({ plan, calendar, url, open }: Props) {
  return (
    <details className="mt-2" open={open}>
      <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm text-muted">
        Calendar link
      </summary>
      <div className="max-w-md space-y-4">
        <Field label="Add this link to your calendar app" htmlFor="calendar-link">
          {/* Whoever has the link can read the plan, so it is never recorded. */}
          <Input id="calendar-link" className="ph-no-capture" value={url} readOnly />
        </Field>
        <form method="post" className="space-y-2">
          <Input type="hidden" name="plan" value={plan} readOnly />
          <div className="flex flex-wrap gap-x-4">
            {SLOTS.map(([slot, label]) => (
              <Checkbox
                key={`${slot} ${calendar.hideSlots.includes(slot)}`}
                name="hide"
                value={slot}
                defaultChecked={calendar.hideSlots.includes(slot)}
                label={label}
              />
            ))}
          </div>
          <Checkbox
            key={String(calendar.hidePast)}
            name="hidePast"
            defaultChecked={calendar.hidePast}
            label="Hide past meals"
          />
          <div>
            <Button type="submit" variant="secondary" name="intent" value="calendar">
              Save
            </Button>
          </div>
        </form>
        <details>
          <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm text-muted">
            Make a new link
          </summary>
          <form method="post" className="space-y-2">
            <Input type="hidden" name="plan" value={plan} readOnly />
            <p className="text-sm">Calendars that use the old link stop working.</p>
            <Button type="submit" variant="destructive" name="intent" value="new-link">
              Replace the link
            </Button>
          </form>
        </details>
      </div>
    </details>
  )
}
