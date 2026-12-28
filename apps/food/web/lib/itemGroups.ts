import type { Schemas } from './api.server'

type ItemName = Schemas['ItemName']

/** Names of items that belong together on the page of all items. */
export interface ItemGroup {
  key: string
  title: string
  items: ItemName[]
}

const GROUPS = [
  { key: 'own', title: 'On the list' },
  { key: 'merged', title: 'Merged' },
  { key: 'left-out', title: 'Left out' }
]

const groupOf = ({ mergedInto, excluded }: ItemName) =>
  mergedInto ? 'merged' : excluded ? 'left-out' : 'own'

/** What is bought by its own name first, then what isn't. */
export const itemGroups = (names: ItemName[]): ItemGroup[] =>
  GROUPS.map((group) => ({
    ...group,
    items: names.filter((one) => groupOf(one) === group.key)
  })).filter(({ items }) => items.length > 0)
