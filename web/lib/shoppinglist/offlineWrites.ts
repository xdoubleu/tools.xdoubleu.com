import { create, isMessage, type DescMessage, type MessageShape } from '@bufbuild/protobuf'
import { defineOfflineWrite } from '@/lib/offline/registry'
import { swrKeys } from '@/lib/swrKeys'
import {
  CategorySchema,
  GetCustomListResponseSchema,
  GetStoreCategoriesResponseSchema,
  ItemCategorySchema,
  ItemNameSchema,
  ListCategoriesResponseSchema,
  ListItemCategoriesResponseSchema,
  ListItemNamesResponseSchema,
  ListStoresResponseSchema,
  ShoppingItemSchema,
  ShoppingListService,
  StoreSchema
} from '@/lib/gen/shoppinglist/v1/shoppinglist_pb'

const { method } = ShoppingListService
const REVALIDATE = '/shoppinglist'

type Named = { name: string }

const byName = (a: Named, b: Named) => a.name.localeCompare(b.name)

/** Mirrors the API's amount formatting (up to 3 decimals, "0" when unset). */
export function formatAmount(raw: string): string {
  const n = Number.parseFloat(raw)
  return n > 0 ? String(Number(n.toFixed(3))) : '0'
}

/** One cached response, under the key it is cached as. */
type CacheEntry = { key: unknown; data: unknown }

/** The cached response a write patches: its key and message type. */
type CacheTarget<D extends DescMessage> = { key: unknown; schema: D }

/** Runs `fn` when the entry is the target's. */
function onTarget<D extends DescMessage>(
  { key, data }: CacheEntry,
  target: CacheTarget<D>,
  fn: (data: MessageShape<D>) => MessageShape<D>
): unknown {
  return key === target.key && isMessage(data, target.schema) ? fn(data) : data
}

type NamedRecord = { id: string; name: string }

function upsert<T extends NamedRecord>(list: T[], entry: T): T[] {
  return [...list.filter((e) => e.id !== entry.id), entry].sort(byName)
}

const customList = swrKeys.shoppingList('')
const categoriesKey = swrKeys.shoppingCategories('')
const listTarget = { key: customList, schema: GetCustomListResponseSchema }
const categoriesTarget = { key: categoriesKey, schema: ListCategoriesResponseSchema }
const storesTarget = { key: swrKeys.stores, schema: ListStoresResponseSchema }

export const createShoppingItemWrite = defineOfflineWrite({
  method: method.createShoppingItem,
  apply: (key, data, req) =>
    onTarget({ key, data }, listTarget, (d) => ({
      ...d,
      items: upsert(
        d.items,
        create(ShoppingItemSchema, {
          id: req.id,
          name: req.name,
          amount: formatAmount(req.amount),
          unit: req.unit
        })
      )
    })),
  describe: (req) => `Add “${req.name}”`,
  revalidate: REVALIDATE
})

export const updateShoppingItemWrite = defineOfflineWrite({
  method: method.updateShoppingItem,
  apply: (key, data, req) =>
    onTarget({ key, data }, listTarget, (d) => ({
      ...d,
      items: d.items
        .map((i) =>
          i.id === req.itemId
            ? { ...i, name: req.name, amount: formatAmount(req.amount), unit: req.unit }
            : i
        )
        .sort(byName)
    })),
  describe: (req) => `Edit “${req.name}”`,
  revalidate: REVALIDATE
})

export const deleteShoppingItemWrite = defineOfflineWrite({
  method: method.deleteShoppingItem,
  apply: (key, data, req) =>
    onTarget({ key, data }, listTarget, (d) => ({
      ...d,
      items: d.items.filter((i) => i.id !== req.itemId)
    })),
  describe: () => 'Delete an item',
  revalidate: REVALIDATE
})

export const createCategoryWrite = defineOfflineWrite({
  method: method.createCategory,
  apply: (key, data, req) =>
    onTarget({ key, data }, categoriesTarget, (d) => ({
      ...d,
      categories: upsert(d.categories, create(CategorySchema, { id: req.id, name: req.name }))
    })),
  describe: (req) => `Add category “${req.name}”`,
  revalidate: REVALIDATE
})

export const renameCategoryWrite = defineOfflineWrite({
  method: method.renameCategory,
  apply: (key, data, req) =>
    onTarget({ key, data }, categoriesTarget, (d) => ({
      ...d,
      categories: d.categories
        .map((c) => (c.id === req.id ? { ...c, name: req.name } : c))
        .sort(byName)
    })),
  describe: (req) => `Rename category to “${req.name}”`,
  revalidate: REVALIDATE
})

export const deleteCategoryWrite = defineOfflineWrite({
  method: method.deleteCategory,
  apply: (key, data, req) => {
    let next = onTarget({ key, data }, categoriesTarget, (d) => ({
      ...d,
      categories: d.categories.filter((c) => c.id !== req.id)
    }))
    next = onTarget(
      { key, data: next },
      { key: swrKeys.itemNames, schema: ListItemNamesResponseSchema },
      (d) => ({
        ...d,
        names: d.names.map((n) => (n.categoryId === req.id ? { ...n, categoryId: '' } : n))
      })
    )
    return onTarget(
      { key, data: next },
      { key: swrKeys.itemCategories, schema: ListItemCategoriesResponseSchema },
      (d) => ({
        ...d,
        items: d.items.filter((i) => i.categoryId !== req.id)
      })
    )
  },
  describe: () => 'Delete a category',
  revalidate: REVALIDATE
})

export const createStoreWrite = defineOfflineWrite({
  method: method.createStore,
  apply: (key, data, req) =>
    onTarget({ key, data }, storesTarget, (d) => ({
      ...d,
      stores: upsert(d.stores, create(StoreSchema, { id: req.id, name: req.name }))
    })),
  describe: (req) => `Add store “${req.name}”`,
  revalidate: REVALIDATE
})

export const renameStoreWrite = defineOfflineWrite({
  method: method.renameStore,
  apply: (key, data, req) =>
    onTarget({ key, data }, storesTarget, (d) => ({
      ...d,
      stores: d.stores.map((s) => (s.id === req.id ? { ...s, name: req.name } : s)).sort(byName)
    })),
  describe: (req) => `Rename store to “${req.name}”`,
  revalidate: REVALIDATE
})

export const deleteStoreWrite = defineOfflineWrite({
  method: method.deleteStore,
  apply: (key, data, req) =>
    onTarget({ key, data }, storesTarget, (d) => ({
      ...d,
      stores: d.stores.filter((s) => s.id !== req.id)
    })),
  describe: () => 'Delete a store',
  revalidate: REVALIDATE
})

function isNameMap(hint: unknown): hint is Record<string, string> {
  return typeof hint === 'object' && hint !== null
}

/** Hint: category id → name, since the request carries only ids. */
export const setStoreCategoriesWrite = defineOfflineWrite({
  method: method.setStoreCategories,
  apply: (key, data, req, hint) =>
    onTarget(
      { key, data },
      { key: swrKeys.storeCategories(req.storeId), schema: GetStoreCategoriesResponseSchema },
      (d) => {
        const names = new Map(d.categories.map((c) => [c.id, c.name]))
        const hinted = isNameMap(hint) ? hint : {}
        return {
          ...d,
          categories: req.categoryIds.flatMap((id) => {
            const name = hinted[id] ?? names.get(id)
            return name === undefined ? [] : [create(CategorySchema, { id, name })]
          })
        }
      }
    ),
  describe: () => 'Reorder store categories',
  revalidate: REVALIDATE
})

export const setItemCategoryWrite = defineOfflineWrite({
  method: method.setItemCategory,
  apply: (key, data, req) => {
    const next = onTarget(
      { key, data },
      { key: swrKeys.itemNames, schema: ListItemNamesResponseSchema },
      (d) => {
        const existing = d.names.find((n) => n.name === req.name)
        const entry = create(ItemNameSchema, {
          name: req.name,
          categoryId: req.categoryId,
          excluded: existing?.excluded ?? false
        })
        return { ...d, names: [...d.names.filter((n) => n.name !== req.name), entry].sort(byName) }
      }
    )
    return onTarget(
      { key, data: next },
      { key: swrKeys.itemCategories, schema: ListItemCategoriesResponseSchema },
      (d) => {
        const rest = d.items.filter((i) => i.name !== req.name)
        const entry = create(ItemCategorySchema, { name: req.name, categoryId: req.categoryId })
        return { ...d, items: req.categoryId ? [...rest, entry].sort(byName) : rest }
      }
    )
  },
  describe: (req) => `Set the category of “${req.name}”`,
  revalidate: REVALIDATE
})

export const setItemExcludedWrite = defineOfflineWrite({
  method: method.setItemExcluded,
  apply: (key, data, req) =>
    onTarget(
      { key, data },
      { key: swrKeys.itemNames, schema: ListItemNamesResponseSchema },
      (d) => ({
        ...d,
        names: d.names.map((n) => (n.name === req.name ? { ...n, excluded: req.excluded } : n))
      })
    ),
  describe: (req) => `${req.excluded ? 'Remove' : 'Restore'} “${req.name}”`,
  revalidate: REVALIDATE
})

/** Mirrors the API's chain flattening: aliases of `name` move along with it. */
export const setItemAliasWrite = defineOfflineWrite({
  method: method.setItemAlias,
  apply: (key, data, req) =>
    onTarget(
      { key, data },
      { key: swrKeys.itemNames, schema: ListItemNamesResponseSchema },
      (d) => {
        const target = req.canonical
          ? d.names.find((n) => n.name === req.canonical)?.mergedInto || req.canonical
          : ''
        return {
          ...d,
          names: d.names.map((n) =>
            n.name === req.name || (target && n.mergedInto === req.name)
              ? { ...n, mergedInto: target }
              : n
          )
        }
      }
    ),
  describe: (req) =>
    req.canonical ? `Merge “${req.name}” into “${req.canonical}”` : `Unmerge “${req.name}”`,
  revalidate: REVALIDATE
})

export const shoppingListWrites = [
  createShoppingItemWrite,
  updateShoppingItemWrite,
  deleteShoppingItemWrite,
  createCategoryWrite,
  renameCategoryWrite,
  deleteCategoryWrite,
  createStoreWrite,
  renameStoreWrite,
  deleteStoreWrite,
  setStoreCategoriesWrite,
  setItemCategoryWrite,
  setItemExcludedWrite,
  setItemAliasWrite
]
