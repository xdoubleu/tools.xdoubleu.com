import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import type { Schemas } from '../lib/api.server'
import type { Catalog } from '../lib/catalog.server'
import type { Kind, MealDraft } from '../lib/mealForm'
import { LineFields } from './LineFields'

interface MealFieldsProps {
  kind: Kind
  draft: MealDraft
  recipes: Schemas['RecipeSummary'][]
  catalog: Catalog
}

type RecipeFieldsProps = Pick<MealFieldsProps, 'draft' | 'recipes'>

function RecipeFields({ draft, recipes }: RecipeFieldsProps) {
  return (
    <div className="flex gap-3">
      <Input type="hidden" name="recipeId" value={draft.recipeId} readOnly />
      <Field label="Recipe" htmlFor="recipe" className="flex-1">
        <Input
          id="recipe"
          name="recipe"
          list="recipes"
          autoComplete="off"
          placeholder="Type a part of its name"
          defaultValue={draft.recipe}
          required
        />
      </Field>
      <Field label="Servings" htmlFor="servings" className="w-24">
        <Input
          id="servings"
          name="servings"
          type="number"
          inputMode="numeric"
          min={1}
          max={1000}
          defaultValue={draft.servings}
          required
        />
      </Field>
      <datalist id="recipes">
        {recipes.map(({ id, name }) => (
          <option key={id} value={name} />
        ))}
      </datalist>
    </div>
  )
}

/** What a meal is: a recipe, items to buy, or something that needs no shopping. */
export function MealFields({ kind, draft, recipes, catalog }: MealFieldsProps) {
  if (kind === 'recipe') return <RecipeFields draft={draft} recipes={recipes} />
  if (kind === 'items') {
    return <LineFields title="Items" what="item" lines={draft.lines} catalog={catalog} />
  }
  return (
    <Field
      label="What happens"
      htmlFor="event"
      hint="Such as dinner with friends. It stays off the shopping list."
    >
      <Textarea id="event" name="event" rows={3} defaultValue={draft.event} required />
    </Field>
  )
}
