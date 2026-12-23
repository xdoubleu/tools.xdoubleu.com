import { useMemo, useState } from 'react'
import type { Recipe } from '@/lib/gen/recipes/v1/recipes_pb'
import type { MealSuggestion } from './useMealCalendarState'
import RecipeCombobox from '@/components/mealplans/RecipeCombobox'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Link } from '@/components/ui/link'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/field'
import { Select } from '@/components/ui/select'
import { Card } from '@/components/ui/card'
import { RemoveButton } from '@/components/ui/remove-button'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { cn } from '@/lib/cn'
import { parseCustomItems, encodeCustomItems, type CustomItem } from '@/lib/customItems'
import { queueItemCategory, useCategories, useItemCategories } from '@/hooks/useIngredientCatalog'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogClose,
  DialogFooter
} from '@/components/ui/dialog'
import { useFormFields } from '@/hooks/useFormFields'

const NO_MATCH_ERROR = 'No recipe with that name. Pick one from the list, or use the Custom tab.'

type Tab = 'recipe' | 'custom' | 'event'

interface MealPlanEntryFormProps {
  open: boolean
  title: string
  recipes: Recipe[]
  suggestedRecipes?: MealSuggestion[]
  initialRecipeId?: string
  initialCustomName?: string
  initialServings?: number
  initialExcludeFromShoppingList?: boolean
  saveLabel?: string
  onSave: (
    recipeId: string,
    customName: string,
    servings: number,
    excludeFromShoppingList: boolean
  ) => void
  /** Enables stacking several recipes before saving (add mode only). */
  onSaveMany?: (entries: StagedRecipe[]) => void
  onCancel: () => void
}

export interface StagedRecipe {
  recipeId: string
  servings: number
}

export default function MealPlanEntryForm({
  open,
  title,
  recipes,
  suggestedRecipes = [],
  initialRecipeId = '',
  initialCustomName = '',
  initialServings = 1,
  initialExcludeFromShoppingList = false,
  saveLabel = 'Save',
  onSave,
  onSaveMany,
  onCancel
}: MealPlanEntryFormProps) {
  const initialTab: Tab = !initialCustomName
    ? 'recipe'
    : initialExcludeFromShoppingList
      ? 'event'
      : 'custom'
  const [tab, setTab] = useState<Tab>(initialTab)
  const [pick, setPick] = useFormFields(() => ({
    recipeId: initialRecipeId,
    servings: initialServings,
    servingsText: String(initialServings),
    typedName: recipes.find((r) => r.id === initialRecipeId)?.name ?? '',
    recipeError: '',
    comboboxKey: 0
  }))
  const { recipeId, servings, servingsText, typedName, recipeError, comboboxKey } = pick
  const setRecipeId = setPick('recipeId')
  const setServings = setPick('servings')
  const setServingsText = setPick('servingsText')
  const setTypedName = setPick('typedName')
  const setRecipeError = setPick('recipeError')
  const setComboboxKey = setPick('comboboxKey')
  // Draft text so the field can be cleared while typing; `servings` keeps the last valid value.
  // Remounts RecipeCombobox so a suggestion chip's name shows in the input.
  const [customItems, setCustomItems] = useState<CustomItem[]>(() => {
    const parsed = initialCustomName ? parseCustomItems(initialCustomName) : []
    return parsed.length > 0 ? parsed : [{ name: '', amount: '', unit: '' }]
  })
  const [saving, setSaving] = useState(false)
  const [staged, setStaged] = useState<StagedRecipe[]>([])

  const { data: categoriesData } = useCategories()
  const { data: itemCategoriesData } = useItemCategories()
  const categories = categoriesData?.categories ?? []

  // Catalog assignments by normalized name, for pre-fill and skipping writes.
  const nameToCategoryId = useMemo(() => {
    const map: Record<string, string> = {}
    for (const entry of itemCategoriesData?.items ?? []) {
      map[entry.name] = entry.categoryId
    }
    return map
  }, [itemCategoriesData])

  const effectiveCategoryId = (item: CustomItem) =>
    item.categoryId ?? nameToCategoryId[item.name.trim().toLowerCase()] ?? ''

  const persistCategories = async () => {
    const seen = new Set<string>()
    for (const item of customItems) {
      const name = item.name.trim()
      const categoryId = effectiveCategoryId(item)
      const key = name.toLowerCase()
      // Skip blanks, dupes, and rows already matching the catalog.
      if (!name || !categoryId || seen.has(key)) continue
      seen.add(key)
      if (nameToCategoryId[key] === categoryId) continue
      await queueItemCategory(name, categoryId)
    }
  }

  // A tap on Add can land before the combobox's blur snap, so resolve the typed name here.
  const resolveRecipeId = () => {
    const name = typedName.trim().toLowerCase()
    return recipeId || recipes.find((r) => r.name.trim().toLowerCase() === name)?.id || ''
  }

  const resetPick = () => {
    setRecipeId('')
    setServings(1)
    setServingsText('1')
    setTypedName('')
    setRecipeError('')
    setComboboxKey((k) => k + 1)
  }

  const stageCurrent = () => {
    const resolvedId = resolveRecipeId()
    if (!resolvedId) {
      setRecipeError(typedName.trim() ? NO_MATCH_ERROR : 'Pick a recipe.')
      return
    }
    setStaged((prev) => [...prev, { recipeId: resolvedId, servings }])
    resetPick()
  }

  const handleSave = async () => {
    if (saving) return
    if (tab === 'recipe') {
      const name = typedName.trim().toLowerCase()
      const resolvedId = resolveRecipeId()
      if (!resolvedId && staged.length > 0 && !name) {
        onSaveMany?.(staged)
        return
      }
      if (!resolvedId) {
        setRecipeError(name ? NO_MATCH_ERROR : 'Pick a recipe.')
        return
      }
      if (staged.length > 0) {
        onSaveMany?.([...staged, { recipeId: resolvedId, servings }])
        return
      }
      onSave(resolvedId, '', servings, false)
    } else {
      const joined = encodeCustomItems(customItems)
      if (!joined) return
      setSaving(true)
      try {
        await persistCategories()
        onSave('', joined, 1, tab === 'event')
      } finally {
        setSaving(false)
      }
    }
  }

  const draftRecipe = recipes.find((r) => r.id === recipeId && r.isDraft)

  const selectSuggestion = (suggestion: MealSuggestion) => {
    setRecipeId(suggestion.recipe.id)
    setServings(suggestion.servings)
    setServingsText(String(suggestion.servings))
    setTypedName(suggestion.recipe.name)
    setRecipeError('')
    setComboboxKey((k) => k + 1)
  }

  const addCustomItem = () =>
    setCustomItems((prev) => [...prev, { name: '', amount: '', unit: '' }])
  const updateCustomItem = (i: number, patch: Partial<CustomItem>) =>
    setCustomItems((prev) => prev.map((item, idx) => (idx === i ? { ...item, ...patch } : item)))
  const removeCustomItem = (i: number) =>
    setCustomItems((prev) => prev.filter((_, idx) => idx !== i))

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) onCancel()
      }}
    >
      <DialogContent side="sheet">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogClose aria-label="Close">×</DialogClose>
        </DialogHeader>

        <SegmentedTabs<Tab>
          aria-label="Meal type"
          className="mb-4"
          value={tab}
          onChange={setTab}
          options={[
            { value: 'recipe', label: 'Recipe' },
            { value: 'custom', label: 'Custom' },
            { value: 'event', label: 'Event' }
          ]}
        />

        {tab === 'recipe' ? (
          <div className="space-y-3">
            {suggestedRecipes.length > 0 && (
              <div className="space-y-1.5">
                <span className="text-xs font-medium text-muted">Suggestions</span>
                <div className="flex flex-wrap gap-x-1.5 gap-y-2.5 pt-1.5">
                  {suggestedRecipes.map((suggestion) => (
                    <div key={suggestion.recipe.id} className="relative">
                      <Button
                        variant={suggestion.recipe.id === recipeId ? 'default' : 'secondary'}
                        size="sm"
                        aria-label={
                          suggestion.fresh ? `${suggestion.recipe.name} (new)` : undefined
                        }
                        onClick={() => selectSuggestion(suggestion)}
                      >
                        {suggestion.recipe.name}
                      </Button>
                      {suggestion.fresh && (
                        <Badge
                          variant="success"
                          aria-hidden="true"
                          className="pointer-events-none absolute -right-1 -top-2 px-1.5 py-0 text-[10px] leading-4"
                        >
                          New
                        </Badge>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            )}
            <RecipeCombobox
              key={comboboxKey}
              recipes={recipes}
              initialValue={recipes.find((r) => r.id === recipeId)?.name || ''}
              onSelect={(id) => {
                setRecipeId(id)
                setRecipeError('')
              }}
              onTextChange={(text) => {
                setTypedName(text)
                setRecipeError('')
              }}
              error={recipeError}
              // Suggestion chips are the quick path; don't open the keyboard over them.
              autoFocus={suggestedRecipes.length === 0}
              onEnter={handleSave}
            />
            <Field label="Servings" htmlFor="meal-entry-servings">
              <Input
                id="meal-entry-servings"
                type="number"
                inputMode="numeric"
                min="1"
                value={servingsText}
                onChange={(e) => {
                  setServingsText(e.target.value)
                  const n = parseInt(e.target.value, 10)
                  if (n >= 1) setServings(n)
                }}
                onBlur={() => setServingsText(String(servings))}
                onKeyDown={(e) => e.key === 'Enter' && handleSave()}
              />
            </Field>
            {onSaveMany && (
              <div className="space-y-2">
                {staged.length > 0 && (
                  <ul aria-label="Recipes to add" className="space-y-1">
                    {staged.map((entry, i) => (
                      <li key={i} className="flex items-center justify-between gap-2 text-sm">
                        <span className="min-w-0 truncate">
                          {recipes.find((r) => r.id === entry.recipeId)?.name} × {entry.servings}
                        </span>
                        <RemoveButton
                          aria-label={`Remove ${recipes.find((r) => r.id === entry.recipeId)?.name ?? 'recipe'}`}
                          onClick={() => setStaged((prev) => prev.filter((_, idx) => idx !== i))}
                        />
                      </li>
                    ))}
                  </ul>
                )}
                <Button variant="link" size="sm" onClick={stageCurrent}>
                  + Add another recipe
                </Button>
              </div>
            )}
            {draftRecipe && (
              <Alert tone="warn">
                {draftRecipe.name} is a draft. Double-check its ingredients and steps before
                planning it.{' '}
                <Link
                  href={`/recipes/${draftRecipe.id}`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-block py-2 underline"
                >
                  Open recipe
                </Link>
              </Alert>
            )}
          </div>
        ) : (
          <div className="space-y-2">
            {customItems.map((item, i) => (
              <Card key={i} variant="inset" className="space-y-2">
                <div className="grid grid-cols-2 gap-2 sm:flex">
                  {tab !== 'event' && (
                    <>
                      <Input
                        type="number"
                        inputMode="decimal"
                        min="0"
                        step="any"
                        value={item.amount}
                        onChange={(e) => updateCustomItem(i, { amount: e.target.value })}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter') {
                            e.preventDefault()
                            if (i === customItems.length - 1) addCustomItem()
                          }
                        }}
                        placeholder="Qty"
                        aria-label={`Amount for item ${i + 1}`}
                        className="min-w-0 sm:w-20 sm:flex-none"
                      />
                      <Input
                        type="text"
                        value={item.unit ?? ''}
                        onChange={(e) => updateCustomItem(i, { unit: e.target.value })}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter') {
                            e.preventDefault()
                            if (i === customItems.length - 1) addCustomItem()
                          }
                        }}
                        placeholder="Unit"
                        aria-label={`Unit for item ${i + 1}`}
                        className="min-w-0 sm:w-20 sm:flex-none"
                      />
                    </>
                  )}
                  <Input
                    type="text"
                    value={item.name}
                    onChange={(e) => updateCustomItem(i, { name: e.target.value })}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') {
                        e.preventDefault()
                        if (i === customItems.length - 1) addCustomItem()
                      }
                    }}
                    placeholder={tab === 'event' ? 'Event name' : `Item ${i + 1}`}
                    aria-label={`Name for item ${i + 1}`}
                    autoFocus={i === 0}
                    className={cn('col-span-2 min-w-0 sm:flex-1')}
                  />
                  {customItems.length > 1 && (
                    <RemoveButton
                      aria-label={`Remove item ${i + 1}`}
                      className="self-center"
                      onClick={() => removeCustomItem(i)}
                    />
                  )}
                </div>
                {categories.length > 0 && tab !== 'event' && (
                  <Select
                    aria-label={`Category for item ${i + 1}`}
                    value={effectiveCategoryId(item)}
                    onChange={(e) => updateCustomItem(i, { categoryId: e.target.value })}
                  >
                    <option value="">-- Category --</option>
                    {categories.map((category) => (
                      <option key={category.id} value={category.id}>
                        {category.name}
                      </option>
                    ))}
                  </Select>
                )}
              </Card>
            ))}
            <Button variant="link" size="sm" className="self-start" onClick={addCustomItem}>
              + Add item
            </Button>
            {tab === 'event' && (
              <p className="text-xs text-muted">Events stay off the shopping list.</p>
            )}
          </div>
        )}

        <DialogFooter>
          <Button variant="secondary" onClick={onCancel} className="flex-1 sm:flex-none">
            Cancel
          </Button>
          <Button onClick={handleSave} disabled={saving} className="flex-1 sm:flex-none">
            {saving ? 'Saving…' : saveLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
