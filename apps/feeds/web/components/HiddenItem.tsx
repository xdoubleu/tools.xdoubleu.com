import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { showDate } from '@platform/lib/times'
import { Button } from '@/components/ui/button'
import type { Schemas } from '../lib/api.server'
import { nameIn } from '../lib/names'
import FeedItemCategories from './FeedItemCategories'
import { ItemCard } from './ItemCard'

type Names = Record<string, string>

function ruleText(rule: Schemas['RuleMatch'] | undefined, names: Names): string {
  if (!rule) return 'Rule deleted'
  const kind = rule.kind === 'category' ? 'Category is' : 'Title contains'
  return `${kind} “${rule.value}” · ${rule.feed ? nameIn(names, rule.feed) : 'All feeds'}`
}

type HiddenItemProps = { item: Schemas['Item']; names: Names; timeZone: string }

/** An item that expired unread or that a rule hid, with why. */
export function HiddenItem({ item, names, timeZone }: HiddenItemProps) {
  const { id, title, filteredAt, expiredAt } = item
  const dateOf = (at: string) => showDate(at, timeZone)
  return (
    <ItemCard
      id={id}
      title={title}
      href={`/${id}`}
      source={nameIn(names, item.feed)}
      actions={
        <KeepPlaceForm anchor="" fields={{ id }} className="flex justify-end">
          <Button type="submit" name="intent" value="restore" variant="secondary">
            Restore
          </Button>
        </KeepPlaceForm>
      }
    >
      <FeedItemCategories categories={item.categories} />
      {filteredAt && (
        <p className="text-sm text-muted wrap-anywhere">{ruleText(item.rule, names)}</p>
      )}
      <p className="text-sm text-subtle">
        {filteredAt
          ? `Filtered ${dateOf(filteredAt)}`
          : `Arrived ${dateOf(item.arrivedAt)} · expired ${dateOf(expiredAt ?? item.arrivedAt)}`}
      </p>
    </ItemCard>
  )
}
