import { useState } from 'react'
import { Button } from '@/components/ui/button'
import type { Schemas } from '../lib/api.server'
import { choiceOf, type Kind, type MealDraft, type RecipeChoice } from '../lib/mealForm'
import { MealFields } from './MealFields'
import { MoreLines } from './MoreLines'
import { Suggestions } from './Suggestions'

interface MealFormProps {
  kind: Kind
  draft: MealDraft
  recipes: Schemas['RecipeSummary'][]
  names: Schemas['ItemName'][]
  /** Recipes that fit the moment, when adding one. */
  suggestions?: Schemas['Suggestion'][]
  /** Offers saving and adding another at the same moment. */
  another?: boolean
}

/** The form of a meal, with the recipe picked while it is filled in. */
export function MealForm({ kind, draft, recipes, names, suggestions, another }: MealFormProps) {
  const [choice, setChoice] = useState<RecipeChoice>(() => choiceOf(draft))
  return (
    <>
      <form method="post" className="space-y-4">
        <MealFields
          kind={kind}
          draft={draft}
          recipes={recipes}
          names={names}
          choice={choice}
          onChoiceChange={setChoice}
        />
        <div className="flex flex-wrap gap-2">
          <Button type="submit">Save</Button>
          {another && (
            <Button type="submit" name="intent" value="another" variant="secondary">
              Save and add another
            </Button>
          )}
          {kind === 'items' && <MoreLines />}
        </div>
      </form>
      {kind === 'recipe' && suggestions && (
        <Suggestions suggestions={suggestions} recipes={recipes} onPick={setChoice} />
      )}
    </>
  )
}
