import { useState, useMemo, useEffect, useRef } from 'react'
import { useCreateRecipe, useUpdateRecipe } from '../../hooks/recipes/useRecipes'
import type { CreateRecipeInput, UpdateRecipeInput } from '../../hooks/recipes/useRecipes'
import {
  useItemNames,
  useItemAliases,
  useIngredientUnits,
  useCategories,
  queueCategory,
  queueItemCategory
} from '@/hooks/useIngredientCatalog'
import type { Recipe } from '@/lib/gen/recipes/v1/recipes_pb'
import { parseFraction } from '../../lib/recipes/parseFraction'
import { indexIngredientUnits, otherRecipeUnits } from '../../lib/recipes/unitConsistency'
import { Button } from '@/components/ui/button'
import { RemoveButton } from '@/components/ui/remove-button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Select } from '@/components/ui/select'
import { Combobox } from '@/components/ui/combobox'
import { Checkbox } from '@/components/ui/checkbox'
import { EFFORTS, MEAL_TYPES } from '../../lib/recipes/categories'

interface RecipeFormProps {
  recipe?: Recipe
  /** `synced` is false for a new recipe still queued offline. */
  onSave: (id: string, synced: boolean) => void
  onCancel: () => void
}

interface IngredientRow {
  name: string
  amount: string
  unit: string
  group: string
  alternativeGroup: string
  categoryId: string
  newCategoryName: string
}

// Sentinel select value that reveals the new-category name input.
const NEW_CATEGORY = '__new__'

const normalizeName = (name: string) => name.toLowerCase().trim()

export default function RecipeForm({ recipe, onSave, onCancel }: RecipeFormProps) {
  const [name, setName] = useState(recipe?.name || '')
  const [servings, setServings] = useState(recipe?.baseServings?.toString() || '1')
  const [batchServings, setBatchServings] = useState(recipe?.batchServings?.toString() || '')
  const [isDraft, setIsDraft] = useState(recipe?.isDraft ?? false)
  const [mealType, setMealType] = useState(recipe?.mealType ?? '')
  const [effort, setEffort] = useState(recipe?.effort ?? '')
  const [steps, setSteps] = useState(recipe?.instructions || '')
  const [ingredients, setIngredients] = useState<IngredientRow[]>(
    recipe?.ingredients?.map((ing) => ({
      name: ing.name,
      amount: ing.amount.toString(),
      unit: ing.unit,
      group: ing.groupName ?? '',
      alternativeGroup: ing.alternativeGroup ?? '',
      categoryId: '',
      newCategoryName: ''
    })) || [
      {
        name: '',
        amount: '',
        unit: '',
        group: '',
        alternativeGroup: '',
        categoryId: '',
        newCategoryName: ''
      }
    ]
  )

  const createRecipe = useCreateRecipe()
  const updateRecipe = useUpdateRecipe()
  const { data: itemNamesData } = useItemNames()
  const { data: categoriesData } = useCategories()
  const categories = categoriesData?.categories ?? []
  const aliases = useItemAliases()
  const { data: ingredientUnitsData } = useIngredientUnits()
  const unitsByName = useMemo(
    () => indexIngredientUnits(ingredientUnitsData?.units ?? []),
    [ingredientUnitsData]
  )

  const itemNameSuggestions = useMemo(
    () => (itemNamesData?.names ?? []).map((n) => n.name),
    [itemNamesData]
  )
  const nameToCategory = useMemo(() => {
    const map = new Map<string, string>()
    for (const n of itemNamesData?.names ?? []) {
      if (n.categoryId) map.set(normalizeName(n.name), n.categoryId)
    }
    return map
  }, [itemNamesData])

  // Pre-fill categories from the catalog once, so user edits aren't clobbered.
  const categoriesPrefilled = useRef(false)
  useEffect(() => {
    if (categoriesPrefilled.current || !recipe?.id || nameToCategory.size === 0) return
    setIngredients((prev) =>
      prev.map((ing) =>
        ing.categoryId
          ? ing
          : { ...ing, categoryId: nameToCategory.get(normalizeName(ing.name)) ?? '' }
      )
    )
    categoriesPrefilled.current = true
  }, [nameToCategory, recipe?.id])

  const addIngredient = () =>
    setIngredients([
      ...ingredients,
      {
        amount: '',
        unit: '',
        name: '',
        group: '',
        alternativeGroup: '',
        categoryId: '',
        newCategoryName: ''
      }
    ])
  const removeIngredient = (index: number) =>
    setIngredients(ingredients.filter((_, i) => i !== index))
  const updateIngredient = (index: number, field: keyof IngredientRow, value: string) => {
    const updated = [...ingredients]
    updated[index] = { ...updated[index], [field]: value }
    setIngredients(updated)
  }

  // Reuse the known spelling and auto-fill its category.
  const selectIngredientName = (index: number, value: string) => {
    const known = nameToCategory.get(normalizeName(value))
    const updated = [...ingredients]
    updated[index] = {
      ...updated[index],
      name: value,
      categoryId: known ?? updated[index].categoryId
    }
    setIngredients(updated)
  }

  // Save chosen categories to the shared name->category catalog, creating new
  // categories first (mirrors the shopping list add-form).
  const syncIngredientCategories = async () => {
    const createdCategories = new Map<string, string>()
    for (const ing of ingredients) {
      const itemName = ing.name.trim()
      if (!itemName) continue

      let categoryId = ing.categoryId
      if (categoryId === NEW_CATEGORY) {
        const newName = ing.newCategoryName.trim()
        if (!newName) continue
        const key = newName.toLowerCase()
        categoryId = createdCategories.get(key) ?? (await queueCategory(newName, categories))
        createdCategories.set(key, categoryId)
      }
      if (!categoryId) continue
      if (nameToCategory.get(normalizeName(itemName)) === categoryId) continue
      await queueItemCategory(itemName, categoryId)
    }
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const parsedBatchServings = batchServings ? parseInt(batchServings, 10) : undefined
      const ingredientPayload = {
        ingredientNames: ingredients.map((ing) => ing.name),
        ingredientAmounts: ingredients.map((ing) => parseFraction(ing.amount)),
        ingredientUnits: ingredients.map((ing) => ing.unit),
        ingredientGroupNames: ingredients.map((ing) => ing.group),
        ingredientAlternativeGroups: ingredients.map((ing) => ing.alternativeGroup)
      }
      const base = {
        name,
        baseServings: parseInt(servings, 10),
        batchServings: parsedBatchServings,
        isDraft,
        mealType,
        effort,
        steps: steps.split('\n').filter((s) => s.trim()),
        ...ingredientPayload
      }

      let savedId: string
      let synced = true
      if (recipe?.id) {
        const req: UpdateRecipeInput = { id: recipe.id, ...base }
        await updateRecipe(req)
        savedId = recipe.id
      } else {
        const req: CreateRecipeInput = base
        ;({ id: savedId, synced } = await createRecipe(req))
      }

      await syncIngredientCategories()
      onSave(savedId, synced)
    } catch (err) {
      console.error('Failed to save recipe:', err)
    }
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <div className="space-y-1.5">
        <Label htmlFor="recipe-name">Recipe name</Label>
        <Input
          id="recipe-name"
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          required
        />
      </div>

      <div className="space-y-1.5">
        <Label htmlFor="recipe-servings">Servings</Label>
        <Input
          id="recipe-servings"
          type="number"
          inputMode="numeric"
          value={servings}
          onChange={(e) => setServings(e.target.value)}
          min="1"
          className="max-w-24"
        />
      </div>

      <div className="space-y-1.5">
        <Label htmlFor="recipe-batch-servings">Batch prep servings</Label>
        <p id="recipe-batch-servings-hint" className="text-xs text-muted">
          When set, the shopping list buys for this many servings instead of summing scheduled
          occurrences. Leave empty to use the scheduled total.
        </p>
        <Input
          id="recipe-batch-servings"
          aria-describedby="recipe-batch-servings-hint"
          type="number"
          inputMode="numeric"
          value={batchServings}
          onChange={(e) => setBatchServings(e.target.value)}
          min="1"
          placeholder="e.g. 10"
          className="max-w-24"
        />
      </div>

      <div className="flex flex-wrap gap-4">
        <div className="space-y-1.5">
          <Label htmlFor="recipe-meal-type">Meal type</Label>
          <Select
            id="recipe-meal-type"
            value={mealType}
            onChange={(e) => setMealType(e.target.value)}
          >
            <option value="">None</option>
            {MEAL_TYPES.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </Select>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="recipe-effort">Effort</Label>
          <Select id="recipe-effort" value={effort} onChange={(e) => setEffort(e.target.value)}>
            <option value="">None</option>
            {EFFORTS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </Select>
        </div>
      </div>

      <div className="space-y-1.5">
        <Checkbox
          id="recipe-is-draft"
          label="Draft"
          checked={isDraft}
          onChange={(e) => setIsDraft(e.target.checked)}
        />
        <p className="text-xs text-muted">
          Mark a recipe you haven&apos;t cooked yet. Drafts stay in the recipe book with a badge but
          are left out of meal-plan suggestions.
        </p>
      </div>

      <div className="space-y-1.5">
        <Label id="recipe-ingredients">Ingredients</Label>
        <div role="group" aria-labelledby="recipe-ingredients" className="space-y-2">
          {ingredients.map((ing, idx) => {
            const otherUnits = ing.name.trim()
              ? otherRecipeUnits(ing, { unitsByName, aliases }, recipe?.id)
              : undefined
            return (
              <div key={idx} className="flex flex-wrap gap-2">
                <Input
                  type="text"
                  aria-label="Amount"
                  placeholder="e.g. 1/3"
                  value={ing.amount}
                  onChange={(e) => updateIngredient(idx, 'amount', e.target.value)}
                  className="min-w-0 flex-1 sm:w-16 sm:flex-none"
                />
                <Input
                  type="text"
                  aria-label="Unit"
                  placeholder="Unit"
                  value={ing.unit}
                  onChange={(e) => updateIngredient(idx, 'unit', e.target.value)}
                  className="min-w-0 flex-1 sm:w-20 sm:flex-none"
                />
                <Combobox
                  value={ing.name}
                  onChange={(value) => updateIngredient(idx, 'name', value)}
                  onSelect={(value) => selectIngredientName(idx, value)}
                  suggestions={itemNameSuggestions}
                  placeholder="Name"
                  aria-label="Name"
                  className="flex-1 min-w-32"
                />
                <Input
                  type="text"
                  aria-label="Group"
                  placeholder="Group (optional)"
                  value={ing.group}
                  onChange={(e) => updateIngredient(idx, 'group', e.target.value)}
                  className="w-full sm:w-28"
                />
                <Input
                  type="text"
                  aria-label="Alternative group"
                  placeholder="Or-group (optional)"
                  value={ing.alternativeGroup}
                  onChange={(e) => updateIngredient(idx, 'alternativeGroup', e.target.value)}
                  className="w-full sm:w-32"
                />
                <Select
                  aria-label="Category"
                  value={ing.categoryId}
                  onChange={(e) => updateIngredient(idx, 'categoryId', e.target.value)}
                  className="w-full sm:w-auto"
                >
                  <option value="">-- Category --</option>
                  {categories.map((category) => (
                    <option key={category.id} value={category.id}>
                      {category.name}
                    </option>
                  ))}
                  <option value={NEW_CATEGORY}>+ New category</option>
                </Select>
                {ing.categoryId === NEW_CATEGORY && (
                  <Input
                    type="text"
                    placeholder="New category"
                    aria-label="New category name"
                    value={ing.newCategoryName}
                    onChange={(e) => updateIngredient(idx, 'newCategoryName', e.target.value)}
                    className="w-full sm:w-32"
                  />
                )}
                {ingredients.length > 1 && (
                  <RemoveButton
                    aria-label={`Remove ingredient ${idx + 1}`}
                    className="self-center"
                    onClick={() => removeIngredient(idx)}
                  />
                )}
                {otherUnits && (
                  <p className="w-full text-xs text-muted">
                    <span className="text-warn" aria-hidden="true">
                      ⚠{' '}
                    </span>
                    Other recipes use {ing.name.trim()} in:{' '}
                    {otherUnits.map((u) => u || 'no unit').join(', ')}
                  </p>
                )}
              </div>
            )
          })}
        </div>
        <Button type="button" variant="secondary" onClick={addIngredient}>
          Add ingredient
        </Button>
      </div>

      <div className="space-y-1.5">
        <Label htmlFor="recipe-steps">Steps</Label>
        <Textarea
          id="recipe-steps"
          value={steps}
          onChange={(e) => setSteps(e.target.value)}
          rows={6}
        />
      </div>

      <div className="flex gap-2">
        <Button type="submit" className="flex-1">
          Save Recipe
        </Button>
        <Button type="button" variant="secondary" onClick={onCancel} className="flex-1">
          Cancel
        </Button>
      </div>
    </form>
  )
}
