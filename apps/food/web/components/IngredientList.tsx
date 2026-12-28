import { SectionHeading } from '@/components/ui/section-heading'
import type { Schemas } from '../lib/api.server'
import { cookingAmount } from '../lib/lines'

type Ingredient = Schemas['Ingredient']
type IngredientListProps = { ingredients: Ingredient[] }

/** Ingredients per part of the recipe, in the order they were filled in. */
function byGroup(ingredients: Ingredient[]) {
  const groups = new Map<string, Ingredient[]>()
  for (const one of ingredients) {
    const group = one.group ?? ''
    groups.set(group, [...(groups.get(group) ?? []), one])
  }
  return [...groups]
}

const isOther = (list: Ingredient[], { alternative }: Ingredient, i: number) =>
  Boolean(alternative) && list.findIndex((one) => one.alternative === alternative) < i

export function IngredientList({ ingredients }: IngredientListProps) {
  return byGroup(ingredients).map(([group, list]) => (
    <section key={group} className="space-y-1">
      {group && <SectionHeading level="eyebrow">{group}</SectionHeading>}
      <ul className="divide-y divide-border">
        {list.map((one, i) => (
          <li key={i} className="break-words py-2">
            {isOther(list, one, i) && <span className="text-muted">or </span>}
            <span className="font-medium">
              {[cookingAmount(one.amount), one.unit].filter(Boolean).join(' ')}
            </span>{' '}
            {one.name}
          </li>
        ))}
      </ul>
    </section>
  ))
}
