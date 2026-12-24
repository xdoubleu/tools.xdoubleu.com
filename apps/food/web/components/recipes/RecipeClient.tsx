import { useState } from 'react'
import { Link } from '@/components/ui/link'
import { useRouter } from '@/hooks/navigation'
import { useRecipe, useDeleteRecipe } from '../../hooks/recipes/useRecipes'
import type { DeleteRecipeInput } from '../../hooks/recipes/useRecipes'
import { useWakeLock } from '@/hooks/useWakeLock'
import { WriteRejectedError } from '@/lib/offline/outbox'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Card } from '@/components/ui/card'
import { SectionHeading } from '@/components/ui/section-heading'
import { PageContainer } from '@/components/ui/page-container'
import { DetailHeader } from '@/components/ui/detail-header'
import { PageHeader } from '@/components/ui/page-header'
import { ErrorState, LoadingState } from '@/components/ui/states'

type RecipeClientProps = { id: string }

type AlternativeGrouped = { alternativeGroup?: string }

export default function RecipeClient({ id }: RecipeClientProps) {
  const [servings, setServings] = useState(0)
  const { data, error, isLoading } = useRecipe(id, servings || undefined)
  const deleteRecipe = useDeleteRecipe()
  const router = useRouter()
  const {
    isActive: cookingModeActive,
    isSupported: wakeLockSupported,
    toggle: toggleCookingMode
  } = useWakeLock()

  const [deleteConfirm, setDeleteConfirm] = useState(false)
  const [deleteError, setDeleteError] = useState('')

  const recipe = data?.recipe
  const isOwner = data?.isOwner ?? false
  const canEdit = data?.canEdit ?? false
  const displayServings = servings || recipe?.baseServings || 1
  const scaledIngredients = data?.scaledIngredients ?? []
  const sortedIngredients = (recipe?.ingredients ?? [])
    .slice()
    .sort((a, b) => a.sortOrder - b.sortOrder)

  type DisplayIngredient = {
    id: string
    name: string
    amount: string | number
    unit: string
    groupName?: string
    /** Non-default option of an or-group. */
    isAlternative: boolean
  }
  const seenAlternativeGroups = new Set<string>()
  const isAlternative = (ing?: AlternativeGrouped) => {
    if (!ing?.alternativeGroup) return false
    const seen = seenAlternativeGroups.has(ing.alternativeGroup)
    seenAlternativeGroups.add(ing.alternativeGroup)
    return seen
  }
  const displayIngredients: DisplayIngredient[] =
    scaledIngredients.length > 0
      ? scaledIngredients.map((scaled, idx) => ({
          id: sortedIngredients[idx]?.id ?? String(idx),
          name: scaled.name,
          amount: scaled.amount,
          unit: scaled.unit,
          groupName: sortedIngredients[idx]?.groupName,
          isAlternative: isAlternative(sortedIngredients[idx])
        }))
      : sortedIngredients.map((ing) => ({
          id: ing.id,
          name: ing.name,
          amount: ing.amount,
          unit: ing.unit,
          groupName: ing.groupName,
          isAlternative: isAlternative(ing)
        }))

  type GroupedSection = { groupName: string | undefined; items: DisplayIngredient[] }
  const groupedIngredients = displayIngredients.reduce<GroupedSection[]>((acc, ing) => {
    const group = ing.groupName ?? undefined
    const existing = acc.find((s) => s.groupName === group)
    if (existing) {
      existing.items.push(ing)
    } else {
      acc.push({ groupName: group, items: [ing] })
    }
    return acc
  }, [])

  const handleServingsChange = (val: number) => {
    setServings(val <= 0 || val === recipe?.baseServings ? 0 : val)
  }

  const handleDelete = async () => {
    if (!recipe) return
    const req: DeleteRecipeInput = { id: recipe.id }
    setDeleteError('')
    try {
      await deleteRecipe(req)
    } catch (err) {
      setDeleteConfirm(false)
      setDeleteError(
        err instanceof WriteRejectedError && err.reason
          ? err.reason
          : 'Couldn’t delete this recipe.'
      )
      return
    }
    router.push('/recipes/list')
  }

  return (
    <PageContainer>
      {!recipe && (
        <PageHeader
          title="Recipe"
          breadcrumb={[{ label: 'Recipes', href: '/recipes/list' }, { label: 'Recipe' }]}
        />
      )}
      {isLoading && !recipe && <LoadingState placement="page" label="recipe" />}
      {error && <ErrorState placement="page" what="recipe" />}
      {deleteError && (
        <Alert tone="danger" className="mb-4">
          {deleteError}
        </Alert>
      )}
      {recipe && (
        <>
          <DetailHeader
            title={recipe.name}
            breadcrumb={[{ label: 'Recipes', href: '/recipes/list' }, { label: recipe.name }]}
            actions={
              canEdit && (
                <Button asChild variant="secondary">
                  <Link href={`/recipes/${recipe.id}/edit`}>Edit</Link>
                </Button>
              )
            }
            menu={
              canEdit && isOwner
                ? [{ label: 'Delete', destructive: true, onSelect: () => setDeleteConfirm(true) }]
                : []
            }
          />
          <ConfirmDialog
            open={deleteConfirm}
            onOpenChange={setDeleteConfirm}
            title={`Delete ${recipe.name}?`}
            description="This can't be undone."
            confirmLabel="Delete"
            destructive
            onConfirm={handleDelete}
          />

          <div className="flex items-center gap-3 mb-6 flex-wrap">
            <span className="text-muted text-sm">Serves</span>
            <Input
              type="number"
              inputMode="numeric"
              min="1"
              value={displayServings}
              onChange={(e) => handleServingsChange(parseInt(e.target.value, 10) || 1)}
              aria-label="Servings"
              className="w-16 px-2"
            />
            {servings > 0 && servings !== recipe.baseServings && (
              <Button variant="link" onClick={() => setServings(0)} className="px-0">
                Reset to {recipe.baseServings}
              </Button>
            )}
            {recipe.batchServings != null && (
              <Badge variant="secondary">Batch prep: {recipe.batchServings} servings</Badge>
            )}
            {recipe.isDraft && <Badge variant="secondary">Draft</Badge>}
            {wakeLockSupported && (
              <Button
                variant={cookingModeActive ? 'default' : 'secondary'}
                onClick={toggleCookingMode}
                className="ml-auto"
              >
                {cookingModeActive ? 'Cooking mode: On' : 'Cooking mode'}
              </Button>
            )}
          </div>

          {displayIngredients.length > 0 && (
            <section className="mb-6">
              <SectionHeading className="mb-3">Ingredients</SectionHeading>
              <div className="space-y-3">
                {groupedIngredients.map((section, sIdx) => {
                  const list = (
                    <ul>
                      {section.items.map((ing, idx) => (
                        <li
                          key={'id' in ing ? ing.id : idx}
                          className="flex gap-2 py-1 border-b last:border-0 border-border"
                        >
                          {ing.isAlternative && <span className="text-subtle">or</span>}
                          <span className="font-medium">
                            {ing.amount} {ing.unit}
                          </span>
                          <span>{ing.name}</span>
                        </li>
                      ))}
                    </ul>
                  )
                  return (
                    <Card key={sIdx} variant="inset" padding="none" className="overflow-hidden">
                      {section.groupName && (
                        <SectionHeading
                          level="eyebrow"
                          className="border-b border-border px-3 py-1.5"
                        >
                          {section.groupName}
                        </SectionHeading>
                      )}
                      <div className="px-3 py-1">{list}</div>
                    </Card>
                  )
                })}
              </div>
            </section>
          )}

          {recipe.instructions && (
            <section className="mb-6">
              <SectionHeading className="mb-3">Instructions</SectionHeading>
              <div className="prose max-w-none whitespace-pre-wrap text-subtle">
                {recipe.instructions}
              </div>
            </section>
          )}
        </>
      )}
    </PageContainer>
  )
}
