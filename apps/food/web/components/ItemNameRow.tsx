import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import type { Schemas } from '../lib/api.server'

/** The one form that saves the category of every item on the page. */
export const CATEGORIES_FORM = 'categories'

interface ItemNameRowProps {
  item: Schemas['ItemName']
  categories: Schemas['Named'][]
}

type ItemProps = Pick<ItemNameRowProps, 'item'>

function MoreActions({ item: { name } }: ItemProps) {
  return (
    <details className="open:basis-full open:pb-2">
      <summary
        aria-label={`More for ${name}`}
        className="inline-flex min-h-11 cursor-pointer items-center px-3 text-sm text-muted"
      >
        More
      </summary>
      <KeepPlaceForm anchor="" fields={{ name }} className="space-y-2">
        <div className="flex gap-2">
          <Input
            name="into"
            aria-label={`Buy ${name} as`}
            placeholder="Buy it as…"
            list="targets"
            autoComplete="off"
            maxLength={200}
          />
          <Button type="submit" name="intent" value="merge" variant="secondary">
            Merge
          </Button>
        </div>
        <Button type="submit" name="intent" value="leave-out" variant="secondary">
          Leave off the list
        </Button>
      </KeepPlaceForm>
    </details>
  )
}

/** A name that items have: its category, or how to get it back on the list. */
export function ItemNameRow({ item, categories }: ItemNameRowProps) {
  const { name, mergedInto, excluded, categoryId } = item
  const label = <span className="min-w-0 flex-1 basis-20 break-words font-medium">{name}</span>
  if (mergedInto || excluded) {
    return (
      <GroupedListItem>
        {label}
        {mergedInto && <span className="text-sm text-muted">{`bought as ${mergedInto}`}</span>}
        <KeepPlaceForm anchor="" fields={{ name }}>
          <Button
            type="submit"
            name="intent"
            value={mergedInto ? 'split' : 'put-back'}
            aria-label={mergedInto ? `Split ${name} off` : `Put ${name} back`}
            variant="secondary"
          >
            {mergedInto ? 'Split off' : 'Put back'}
          </Button>
        </KeepPlaceForm>
      </GroupedListItem>
    )
  }
  return (
    <GroupedListItem>
      {label}
      {categories.length > 0 && (
        <>
          <Input type="hidden" name="item" value={name} form={CATEGORIES_FORM} readOnly />
          <Select
            name="category"
            form={CATEGORIES_FORM}
            aria-label={`Category of ${name}`}
            defaultValue={categoryId}
            className="min-w-0 flex-1 basis-28"
          >
            <option value="">None</option>
            {categories.map((category) => (
              <option key={category.id} value={category.id}>
                {category.name}
              </option>
            ))}
          </Select>
        </>
      )}
      <MoreActions item={item} />
    </GroupedListItem>
  )
}
