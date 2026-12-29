import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import type { Schemas } from '../lib/api.server'

const SLOTS = [
  ['breakfast', 'Hide breakfast'],
  ['noon', 'Hide noon'],
  ['evening', 'Hide evening']
] as const

type Props = {
  plan: string
  calendar: Schemas['CalendarSettings']
  open: boolean
}

/** Makes a personal calendar link for a plan, and chooses what it leaves out. */
export function CalendarLink({ plan, calendar, open }: Props) {
  return (
    <details className="mt-2" open={open}>
      <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm text-muted">
        Calendar link
      </summary>
      <div className="max-w-md space-y-4">
        <p className="text-sm">
          Make a link for your calendar app. It works for you only and stops when you lose access to
          Food.
        </p>
        <form method="post" action="/calendar/connect">
          <Input type="hidden" name="plan" value={plan} readOnly />
          <Button type="submit" variant="secondary">
            Make a calendar link
          </Button>
        </form>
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
      </div>
    </details>
  )
}
