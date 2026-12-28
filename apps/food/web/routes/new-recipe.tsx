import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { PageHeader } from '@/components/ui/page-header'
import { food } from '../app'
import { RecipeForm } from '../components/RecipeForm'
import { NEW_RECIPE } from '../lib/recipe'
import { loadRecipeForm, saveRecipe } from '../lib/recipe.server'

export const loader = (visit: LoaderFunctionArgs) => loadRecipeForm(visit)

export const action = (visit: ActionFunctionArgs) => saveRecipe(visit)

export default function NewRecipePage() {
  const form = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  return (
    <AppFrame app={food}>
      <title>New recipe</title>
      <PageHeader
        title="New recipe"
        breadcrumb={[{ label: 'Recipes', href: '/recipes' }, { label: 'New recipe' }]}
      />
      <RecipeForm {...form} draft={attempt?.draft ?? NEW_RECIPE} error={attempt?.error} />
    </AppFrame>
  )
}
