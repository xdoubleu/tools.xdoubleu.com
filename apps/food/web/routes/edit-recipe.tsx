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
import { getRecipe, loadRecipeForm, saveRecipe } from '../lib/recipe.server'
import { draftOf } from '../lib/recipe'

export async function loader(visit: LoaderFunctionArgs) {
  const [recipe, form] = await Promise.all([getRecipe(visit), loadRecipeForm(visit)])
  return { id: recipe.id, name: recipe.name, saved: draftOf(recipe, form.catalog.names), form }
}

export const action = (visit: ActionFunctionArgs) => saveRecipe(visit, visit.params.id)

export default function EditRecipePage() {
  const { id, name, saved, form } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  return (
    <AppFrame app={food}>
      <title>{`Edit ${name}`}</title>
      <PageHeader
        title="Edit recipe"
        breadcrumb={[
          { label: 'Recipes', href: '/recipes' },
          { label: name, href: `/recipes/${id}` },
          { label: 'Edit' }
        ]}
      />
      <RecipeForm {...form} id={id} draft={attempt?.draft ?? saved} error={attempt?.error} />
    </AppFrame>
  )
}
