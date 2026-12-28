import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import type { Schemas } from '../lib/api.server'
import type { Catalog } from '../lib/catalog.server'
import type { RecipeDraft } from '../lib/recipe'
import { EFFORTS, MEAL_TYPES } from '../lib/recipes/categories'
import { indexIngredientUnits, otherRecipeUnits } from '../lib/recipes/unitConsistency'
import type { Line } from '../lib/lines'
import { LineFields } from './LineFields'
import { MoreLines } from './MoreLines'

interface RecipeFormProps {
  draft: RecipeDraft
  /** The recipe being changed; a new one has none. */
  id?: string
  catalog: Catalog
  units: Schemas['IngredientUnit'][]
  error?: string
}

type DraftProps = Pick<RecipeFormProps, 'draft'>

function ServingFields({ draft }: DraftProps) {
  return (
    <>
      <Field label="Servings" htmlFor="baseServings" hint="How many people the amounts are for.">
        <Input
          id="baseServings"
          name="baseServings"
          type="number"
          inputMode="numeric"
          min={1}
          max={1000}
          required
          defaultValue={draft.baseServings}
        />
      </Field>
      <Field
        label="Batch size"
        htmlFor="batchServings"
        hint="Only if you always cook this many at once; the shopping list then buys for it."
      >
        <Input
          id="batchServings"
          name="batchServings"
          type="number"
          inputMode="numeric"
          min={1}
          max={1000}
          defaultValue={draft.batchServings}
        />
      </Field>
    </>
  )
}

function KindFields({ draft }: DraftProps) {
  return (
    <>
      <Field label="Kind of meal" htmlFor="mealType">
        <Select id="mealType" name="mealType" defaultValue={draft.mealType}>
          <option value="">Not set</option>
          {MEAL_TYPES.map(({ value, label }) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </Select>
      </Field>
      <Field label="Effort" htmlFor="effort">
        <Select id="effort" name="effort" defaultValue={draft.effort}>
          <option value="">Not set</option>
          {EFFORTS.map(({ value, label }) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </Select>
      </Field>
    </>
  )
}

/** Everything about a recipe, for a new one and for one that is there. */
export function RecipeForm({ draft, id, catalog, units, error }: RecipeFormProps) {
  const index = {
    unitsByName: indexIngredientUnits(units),
    aliases: Object.fromEntries(
      catalog.names.flatMap(({ name, mergedInto }) => (mergedInto ? [[name, mergedInto]] : []))
    )
  }
  const hintOf = (line: Line) => {
    const others = otherRecipeUnits(line, index, id)
    return others && `Other recipes use ${others.map((unit) => unit || 'no unit').join(' or ')}.`
  }
  return (
    <form method="post" className="space-y-6">
      {error && <Alert tone="danger">{error}</Alert>}
      <Field label="Name" htmlFor="name">
        <Input id="name" name="name" defaultValue={draft.name} maxLength={500} required />
      </Field>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <ServingFields draft={draft} />
        <KindFields draft={draft} />
      </div>
      <Checkbox
        id="draft"
        name="draft"
        defaultChecked={draft.draft}
        label="Draft: not cooked yet, so never suggested"
      />
      <Field label="Instructions" htmlFor="instructions" hint="One step on each line.">
        <Textarea
          id="instructions"
          name="instructions"
          rows={8}
          maxLength={50000}
          defaultValue={draft.instructions}
        />
      </Field>
      <LineFields
        title="Ingredients"
        what="ingredient"
        lines={draft.lines}
        catalog={catalog}
        grouped
        hintOf={hintOf}
      />
      <div className="flex flex-wrap gap-2">
        <Button type="submit">Save recipe</Button>
        <MoreLines />
      </div>
    </form>
  )
}
