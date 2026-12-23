import { Button } from '@/components/ui/button'
import { useMemo, useState } from 'react'
import {
  useCustomList,
  useAllMealPlanExportItems,
  useAllPlanIngredientGroups
} from '@/hooks/useShoppingList'
import { useCategories, useItemAliases, useItemCategories } from '@/hooks/useIngredientCatalog'
import ShoppingList from '@/components/shoppinglist/ShoppingList'
import ExportDialog from '@/components/shoppinglist/ExportDialog'
import AddItemForm from '@/components/shoppinglist/AddItemForm'
import MealPlanGroupFilter from '@/components/shoppinglist/MealPlanGroupFilter'
import MealPlanItemsPreview from '@/components/shoppinglist/MealPlanItemsPreview'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader, PageHeaderSettingsLink } from '@/components/ui/page-header'
import { ErrorState, LoadingState } from '@/components/ui/states'
import { enqueueWrite } from '@/lib/offline/outbox'
import { deleteShoppingItemWrite, updateShoppingItemWrite } from '@/lib/shoppinglist/offlineWrites'
import type { ShoppingItem as ShoppingItemExport } from '@/lib/shoppinglist/shoppingExport'
import type { ShoppingItem } from '@/lib/gen/shoppinglist/v1/shoppinglist_pb'

function toExportItem(item: ShoppingItem): ShoppingItemExport {
  return {
    id: item.id || undefined,
    amount: item.amount,
    unit: item.unit,
    name: item.name
  }
}

type ShoppingItemValues = { name: string; amount: string; unit: string }

export default function ShoppingListPageClient() {
  const [showExport, setShowExport] = useState(false)
  const [excludedGroups, setExcludedGroups] = useState<Set<string>>(new Set())

  const { data, error, isLoading } = useCustomList()
  const { data: categoriesData } = useCategories()
  const categories = categoriesData?.categories ?? []
  const { data: itemCategoriesData } = useItemCategories()
  const categoryNameById = new Map(categories.map((c) => [c.id, c.name]))
  const categoryByItem = new Map(
    (itemCategoriesData?.items ?? []).map((ic) => [
      ic.name.trim().toLowerCase(),
      categoryNameById.get(ic.categoryId) ?? ''
    ])
  )

  const items = (data?.items ?? []).map(toExportItem)
  // The export shows merged names; the editable list keeps what was typed.
  const aliases = useItemAliases()
  const exportCustomItems = items.map((item) => ({
    ...item,
    name: aliases[item.name.trim().toLowerCase()] ?? item.name
  }))

  const { data: groupsData } = useAllPlanIngredientGroups()
  const { data: mealExportData, isLoading: mealLoading } = useAllMealPlanExportItems(
    Array.from(excludedGroups)
  )

  // Mapped once so the preview and ExportDialog share one source and fetch.
  const mealItems: ShoppingItemExport[] = useMemo(
    () =>
      (mealExportData?.items ?? []).map((item) => ({
        name: item.name,
        amount: item.amount,
        unit: item.unit,
        recipeName: item.recipeName,
        groupName: item.groupName || undefined
      })),
    [mealExportData]
  )

  const toggleGroup = (groupName: string) =>
    setExcludedGroups((prev) => {
      const next = new Set(prev)
      if (next.has(groupName)) next.delete(groupName)
      else next.add(groupName)
      return next
    })

  const handleDelete = async (itemId: string) => {
    await enqueueWrite(deleteShoppingItemWrite, { itemId })
  }

  const handleEdit = async (itemId: string, values: ShoppingItemValues) => {
    await enqueueWrite(updateShoppingItemWrite, {
      itemId,
      name: values.name,
      amount: values.amount || '0',
      unit: values.unit
    })
  }

  return (
    <PageContainer>
      <PageHeader
        title="Shopping list"
        actions={
          <>
            {data && (
              <Button variant="secondary" onClick={() => setShowExport(true)}>
                Export
              </Button>
            )}
            <PageHeaderSettingsLink href="/shoppinglist/settings" />
          </>
        }
      />

      <AddItemForm categories={categories} />

      {isLoading && <LoadingState placement="page" />}
      {error && !data && <ErrorState placement="page" what="shopping list" />}
      {data && (
        <ShoppingList
          items={items}
          onDelete={handleDelete}
          onEdit={handleEdit}
          categoryOrder={categories.map((c) => c.name)}
          categoryOf={(item) => categoryByItem.get(item.name.trim().toLowerCase()) ?? ''}
        />
      )}

      <div className="mt-8 space-y-6">
        <MealPlanGroupFilter
          groups={groupsData?.groups ?? []}
          excludedGroups={excludedGroups}
          onToggle={toggleGroup}
        />
        <MealPlanItemsPreview mealItems={mealItems} isLoading={mealLoading} />
      </div>

      {showExport && (
        <ExportDialog
          customItems={exportCustomItems}
          mealItems={mealItems}
          onClose={() => setShowExport(false)}
        />
      )}
    </PageContainer>
  )
}
