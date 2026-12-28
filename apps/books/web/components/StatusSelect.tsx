import { Select, type SelectProps } from '@/components/ui/select'
import { shelfChoices } from '../lib/library'

interface StatusSelectProps extends SelectProps {
  /** The ones someone made. */
  shelves: string[]
}

/** Every shelf a book can be on. */
export const StatusSelect = ({ shelves, ...props }: StatusSelectProps) => (
  <Select {...props}>
    {shelfChoices(shelves).map(({ value, label }) => (
      <option key={value} value={value}>
        {label}
      </option>
    ))}
  </Select>
)
