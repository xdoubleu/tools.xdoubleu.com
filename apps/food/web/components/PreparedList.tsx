import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { formatQuantity } from '@/lib/format'
import { formatOrigins, type ShoppingItem } from '../lib/shoppinglist/shoppingExport'

interface PreparedListProps {
  'aria-label': string
  items: ShoppingItem[]
}

/** "200 g + 1 piece" is no number, so only a plain amount is written as one. */
const labelOf = ({ amount, unit, name }: ShoppingItem) =>
  amount.includes(' + ')
    ? [amount, unit, name].filter(Boolean).join(' ')
    : formatQuantity(amount, unit, name)

/** Items that are added up, and where each comes from. */
export function PreparedList({ 'aria-label': label, items }: PreparedListProps) {
  return (
    <GroupedList aria-label={label}>
      {items.map((item) => (
        <GroupedListItem key={item.name} className="gap-x-2 gap-y-0">
          <span className="min-w-0 break-words">{labelOf(item)}</span>
          {item.origins && (
            <span className="min-w-0 break-words text-sm text-muted">
              {formatOrigins(item.origins).trim()}
            </span>
          )}
        </GroupedListItem>
      ))}
    </GroupedList>
  )
}
