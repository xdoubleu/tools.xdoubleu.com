import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import type { Catalog } from '../lib/catalog.server'
import type { Line } from '../lib/lines'

interface ItemFieldsProps {
  /** Tells the fields of one form from those of another. */
  id: string
  line?: Partial<Line>
  catalog: Catalog
}

/** What people can say about an item besides its name. */
export function ItemFields({ id, line = {}, catalog }: ItemFieldsProps) {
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
      <Field label="Category" htmlFor={`${id}-category`}>
        <Select id={`${id}-category`} name="category" defaultValue={line.category}>
          <option value="">As it is</option>
          {catalog.categories.map((category) => (
            <option key={category.id} value={category.id}>
              {category.name}
            </option>
          ))}
        </Select>
      </Field>
      <Field label="Or a new one" htmlFor={`${id}-new-category`}>
        <Input
          id={`${id}-new-category`}
          name="newCategory"
          autoComplete="off"
          defaultValue={line.newCategory}
          maxLength={200}
        />
      </Field>
    </div>
  )
}
