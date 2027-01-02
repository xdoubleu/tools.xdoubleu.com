import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import type { Schemas } from '../lib/api.server'
import type { RecipeChoice } from '../lib/mealForm'

interface SuggestionsProps {
  suggestions: Schemas['Suggestion'][]
  recipes: Schemas['RecipeSummary'][]
  /** Puts the recipe into the form; without JavaScript the form still plans it. */
  onPick: (choice: RecipeChoice) => void
}

/** Recipes that fit the moment; picking one fills in the form. */
export function Suggestions({ suggestions, recipes, onPick }: SuggestionsProps) {
  const names = new Map(recipes.map(({ id, name }) => [id, name]))
  const known = suggestions.flatMap((suggestion) => {
    const name = names.get(suggestion.recipeId)
    return name === undefined ? [] : [{ ...suggestion, name }]
  })
  if (known.length === 0) return null
  return (
    <section className="space-y-2">
      <SectionHeading level="eyebrow" as="h2">
        Suggestions
      </SectionHeading>
      <ul className="flex flex-wrap gap-2">
        {known.map(({ recipeId, servings, fresh, name }) => {
          const choice = { recipeId, recipe: name, servings: String(servings) }
          return (
            <li key={recipeId} className="max-w-full">
              <form
                method="post"
                onSubmit={(event) => {
                  event.preventDefault()
                  onPick(choice)
                }}
              >
                <Input type="hidden" name="recipeId" value={recipeId} readOnly />
                <Input type="hidden" name="recipe" value={name} readOnly />
                <Input type="hidden" name="servings" value={servings} readOnly />
                <Button
                  type="submit"
                  variant="secondary"
                  className="h-auto min-h-11 max-w-full flex-wrap justify-start gap-x-2 gap-y-0 py-2 whitespace-normal text-left"
                >
                  <span className="min-w-0 break-words">{name}</span>
                  {fresh && <span className="font-normal text-muted">not had lately</span>}
                </Button>
              </form>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
