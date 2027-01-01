import { ChefHat } from 'lucide-react'
import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ChoiceLinks } from '@platform/components/ChoiceLinks'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { Input } from '@/components/ui/input'
import { LinkCard } from '@/components/ui/link-card'
import { PageHeader, PageHeaderLink } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { pluralize } from '@/lib/format'
import { food } from '../app'
import { allRecipes, type Schemas } from '../lib/api.server'
import { filterChoices, filterFields, filterRecipes, readFilter } from '../lib/recipeFilter'
import { effortLabel, mealTypeLabel } from '../lib/recipes/categories'

export async function loader(visit: LoaderFunctionArgs) {
  const filter = readFilter(new URL(visit.request.url).searchParams)
  const all = await allRecipes(visit)
  return { recipes: filterRecipes(all, filter), any: all.length > 0, filter }
}

type RecipeCardProps = { recipe: Schemas['RecipeSummary'] }

function RecipeCard({ recipe }: RecipeCardProps) {
  const { id, name, baseServings, draft, mealType, effort } = recipe
  const facts = [pluralize(baseServings, 'serving'), mealTypeLabel(mealType), effortLabel(effort)]
  return (
    <LinkCard href={`/recipes/${id}`}>
      <span className="block break-words font-semibold">{name}</span>
      <span className="block text-sm text-muted">{facts.filter(Boolean).join(' · ')}</span>
      {draft && <Badge variant="warn">Draft</Badge>}
    </LinkCard>
  )
}

export default function RecipesPage() {
  const { recipes, any, filter } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={food} current="/recipes">
      <title>Recipes</title>
      <PageHeader
        title="Recipes"
        actions={<PageHeaderLink href="/recipes/new">New recipe</PageHeaderLink>}
      />
      {any ? (
        <div className="space-y-4">
          <form role="search" className="flex gap-2">
            {filterFields({ ...filter, search: '' }).map(([name, value]) => (
              <Input key={name} type="hidden" name={name} value={value} readOnly />
            ))}
            <Input
              type="search"
              name="q"
              aria-label="Search recipes"
              placeholder="Search recipes"
              defaultValue={filter.search}
            />
            <Button type="submit" variant="secondary">
              Search
            </Button>
          </form>
          <div className="flex flex-wrap items-center gap-2">
            <ChoiceLinks aria-label="Filters" choices={filterChoices(filter)} />
            <p role="status" className="ml-auto text-sm text-muted">
              {pluralize(recipes.length, 'recipe')}
            </p>
          </div>
          {recipes.length === 0 && <EmptyState>No recipes match.</EmptyState>}
          <CollectionGrid columns={2}>
            {recipes.map((recipe) => (
              <RecipeCard key={recipe.id} recipe={recipe} />
            ))}
          </CollectionGrid>
        </div>
      ) : (
        <EmptyState icon={ChefHat}>No recipes yet. Add your first one.</EmptyState>
      )}
    </AppFrame>
  )
}
