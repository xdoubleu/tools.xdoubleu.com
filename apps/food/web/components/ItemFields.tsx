import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import type { Line } from '../lib/lines'

interface ItemFieldsProps {
  /** Tells the fields of one form from those of another. */
  id: string
  line?: Partial<Line>
}

/** What people can say about an item besides its name. */
export function ItemFields({ id, line = {} }: ItemFieldsProps) {
  return (
    <div className="grid grid-cols-2 gap-3">
      <Field label="Amount" htmlFor={`${id}-amount`}>
        <Input
          id={`${id}-amount`}
          name="amount"
          autoComplete="off"
          defaultValue={line.amount}
          placeholder="1½"
        />
      </Field>
      <Field label="Unit" htmlFor={`${id}-unit`}>
        <Input
          id={`${id}-unit`}
          name="unit"
          autoComplete="off"
          defaultValue={line.unit}
          maxLength={50}
        />
      </Field>
    </div>
  )
}
