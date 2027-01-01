import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import type { Schemas } from '../lib/api.server'
import {
  chooseRecipe,
  recipeFor,
  type Kind,
  type MealDraft,
  type RecipeChoice
} from '../lib/mealForm'
import { LineFields } from './LineFields'

interface MealFieldsProps {
  kind: Kind
  draft: MealDraft
  recipes: Schemas['RecipeSummary'][]
  names: Schemas['ItemName'][]
  choice: RecipeChoice
  onChoiceChange: (choice: RecipeChoice) => void
}

type RecipeFieldsProps = Pick<MealFieldsProps, 'recipes' | 'choice' | 'onChoiceChange'>

function RecipeFields({ recipes, choice, onChoiceChange }: RecipeFieldsProps) {
  const draftRecipe = recipeFor(recipes, choice)
  return (
    <>
      <div className="flex gap-3">
        <Input type="hidden" name="recipeId" value={choice.recipeId} readOnly />
        <Field label="Recipe" htmlFor="recipe" className="flex-1">
          <Input
            id="recipe"
            name="recipe"
            list="recipes"
            autoComplete="off"
            placeholder="Type a part of its name"
            value={choice.recipe}
            onChange={(event) => onChoiceChange(chooseRecipe(recipes, choice, event.target.value))}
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
            value={choice.servings}
            onChange={(event) => onChoiceChange({ ...choice, servings: event.target.value })}
            required
          />
        </Field>
        <datalist id="recipes">
          {recipes.map(({ id, name }) => (
            <option key={id} value={name} />
          ))}
        </datalist>
      </div>
      {draftRecipe?.draft && (
        <Alert tone="warn" className="space-y-1">
          <p>
            {`${draftRecipe.name} is a draft. Double-check its ingredients and steps before planning it.`}
          </p>
          <Button asChild variant="link" className="px-0">
            <a href={`/recipes/${draftRecipe.id}`} target="_blank" rel="noreferrer">
              Open recipe
            </a>
          </Button>
        </Alert>
      )}
    </>
  )
}

/** What a meal is: a recipe, items to buy, or something that needs no shopping. */
export function MealFields({ kind, draft, recipes, names, ...choiceProps }: MealFieldsProps) {
  if (kind === 'recipe') {
    return <RecipeFields recipes={recipes} {...choiceProps} />
  }
  if (kind === 'items') {
    return <LineFields title="Items" what="item" lines={draft.lines} names={names} />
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
