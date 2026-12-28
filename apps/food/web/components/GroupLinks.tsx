import { ChoiceLinks } from '@platform/components/ChoiceLinks'
import type { Schemas } from '../lib/api.server'

interface GroupLinksProps {
  /** The page's own address, without what it leaves out. */
  path: string
  groups: Schemas['Group'][]
  /** The names of the groups that are left out. */
  without: string[]
  /** Which store the page is for, if any. */
  store?: string
}

/** Turns parts of the planned recipes, such as a sauce, on or off the list. */
export function GroupLinks({ path, groups, without, store = '' }: GroupLinksProps) {
  if (groups.length === 0) return null
  const recipes = new Map<string, Set<string>>()
  for (const { name, recipeName } of groups) {
    recipes.set(name, (recipes.get(name) ?? new Set()).add(recipeName))
  }
  const hrefOf = (name: string) => {
    const left = without.includes(name) ? without.filter((one) => one !== name) : [...without, name]
    const params = new URLSearchParams(left.map((one) => ['without', one]))
    if (store) params.set('store', store)
    return params.size ? `${path}?${params}` : path
  }
  return (
    <div className="space-y-2">
      <p className="text-sm text-muted">Tap a part of a recipe to leave it out or put it back.</p>
      <ChoiceLinks
        aria-label="Parts of recipes"
        choices={[...recipes].map(([name, from]) => ({
          label: `${name} (${[...from].join(', ')})`,
          active: !without.includes(name),
          href: hrefOf(name)
        }))}
      />
    </div>
  )
}
