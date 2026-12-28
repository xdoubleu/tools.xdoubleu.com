import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { accepted } from '@platform/lib/api.server'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DetailHeader } from '@/components/ui/detail-header'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeaderLink } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { food } from '../app'
import { IngredientList } from '../components/IngredientList'
import { foodApi, type Schemas } from '../lib/api.server'
import { getRecipe } from '../lib/recipe.server'
import { effortLabel, mealTypeLabel } from '../lib/recipes/categories'

export const loader = (visit: LoaderFunctionArgs) => getRecipe(visit)

/** Deletes the recipe; the page has no other form that changes something. */
export async function action(visit: ActionFunctionArgs) {
  const params = { path: { id: visit.params.id ?? '' } }
  const answer = await foodApi(visit).DELETE('/food/recipes/{id}', { params })
  if (answer.response.status === 409) {
    return data({ error: 'This recipe is used in a meal plan; remove it there first.' }, 409)
  }
  accepted(visit, answer)
  return redirect('/recipes')
}

type RecipeProps = { recipe: Schemas['Recipe'] }

function Servings({ recipe }: RecipeProps) {
  return (
    <form className="flex flex-wrap items-end gap-2">
      <Field label="Servings" htmlFor="servings" className="w-24">
        <Input
          id="servings"
          name="servings"
          type="number"
          inputMode="numeric"
          min={1}
          max={1000}
          defaultValue={recipe.servings}
          required
        />
      </Field>
      <Button type="submit" variant="secondary">
        Adjust
      </Button>
      {recipe.servings !== recipe.baseServings && (
        <Button asChild variant="ghost">
          <a href={`/recipes/${recipe.id}`}>{`Back to ${recipe.baseServings}`}</a>
        </Button>
      )}
    </form>
  )
}

export default function RecipePage() {
  const recipe = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const { id, name, draft, batchServings, ingredients, instructions } = recipe
  return (
    <AppFrame app={food}>
      <title>{name}</title>
      <DetailHeader
        breadcrumb={[{ label: 'Recipes', href: '/recipes' }, { label: name }]}
        title={name}
        meta={
          [mealTypeLabel(recipe.mealType), effortLabel(recipe.effort)]
            .filter(Boolean)
            .join(' · ') || undefined
        }
        actions={
          <>
            <Button
              type="button"
              id="cooking-mode"
              variant="secondary"
              aria-pressed={false}
              hidden
              className="aria-pressed:border-accent aria-pressed:bg-accent/10"
            >
              Keep screen on
            </Button>
            <PageHeaderLink href={`/recipes/${id}/edit`}>Edit</PageHeaderLink>
          </>
        }
      />
      <div className="space-y-6">
        {attempt && <Alert tone="danger">{attempt.error}</Alert>}
        {(draft || batchServings) && (
          <p className="flex flex-wrap gap-2">
            {draft && <Badge variant="warn">Draft</Badge>}
            {batchServings && (
              <Badge variant="secondary">{`Cooked for ${batchServings} at once`}</Badge>
            )}
          </p>
        )}
        <Servings recipe={recipe} />
        {ingredients.length > 0 && (
          <section className="space-y-3">
            <SectionHeading>Ingredients</SectionHeading>
            <IngredientList ingredients={ingredients} />
          </section>
        )}
        {instructions && (
          <section className="space-y-3">
            <SectionHeading>Instructions</SectionHeading>
            <ol className="list-decimal space-y-3 pl-6">
              {instructions.split('\n').map((step, i) => (
                <li key={i} className="break-words">
                  {step}
                </li>
              ))}
            </ol>
          </section>
        )}
        {recipe.mine && <ConfirmDelete what="recipe" note="This can't be undone." />}
      </div>
      <script src="/food-cooking.js" />
    </AppFrame>
  )
}
