import type { Schemas } from './api.server'

type ItemName = Schemas['ItemName']

export const MERGED = 'merged'
export const LEFT_OUT = 'left-out'
const NONE = 'none'

/** Names of items that belong together on the page of all items. */
export interface ItemGroup {
  key: string
  title: string
  items: ItemName[]
}

const groupOf = ({ mergedInto, excluded, categoryId }: ItemName) => {
  if (mergedInto) return MERGED
  if (excluded) return LEFT_OUT
  return categoryId || NONE
}

/** What has no category first, then the categories, then what isn't bought by its own name. */
export function itemGroups(names: ItemName[], categories: Schemas['Named'][]): ItemGroup[] {
  const titles = [
    { key: NONE, title: 'No category' },
    ...categories.map(({ id, name }) => ({ key: id, title: name })),
    { key: MERGED, title: 'Merged' },
    { key: LEFT_OUT, title: 'Left out' }
  ]
  return titles
    .map((group) => ({ ...group, items: names.filter((one) => groupOf(one) === group.key) }))
    .filter(({ items }) => items.length > 0)
}
