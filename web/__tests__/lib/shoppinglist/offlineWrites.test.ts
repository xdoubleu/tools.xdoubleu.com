import { create, type DescMessage, type MessageInitShape } from '@bufbuild/protobuf'
import type { OfflineWrite } from '@/lib/offline/registry'
import { swrKeys } from '@/lib/swrKeys'
import {
  GetCustomListResponseSchema,
  GetStoreCategoriesResponseSchema,
  ListCategoriesResponseSchema,
  ListItemCategoriesResponseSchema,
  ListItemNamesResponseSchema,
  ListStoresResponseSchema
} from '@/lib/gen/shoppinglist/v1/shoppinglist_pb'
import {
  createCategoryWrite,
  createShoppingItemWrite,
  createStoreWrite,
  deleteCategoryWrite,
  deleteShoppingItemWrite,
  deleteStoreWrite,
  formatAmount,
  renameCategoryWrite,
  renameStoreWrite,
  setItemAliasWrite,
  setItemCategoryWrite,
  setItemExcludedWrite,
  setStoreCategoriesWrite,
  shoppingListWrites,
  updateShoppingItemWrite
} from '@/lib/shoppinglist/offlineWrites'

// Applies a write to `data` under `key` the way the outbox does.
/** The cached response a write is applied to, and the hint it was queued with. */
type Cached = { key: unknown; data: unknown; hint?: unknown }

function run<I extends DescMessage>(
  write: OfflineWrite<I>,
  init: MessageInitShape<I>,
  { key, data, hint }: Cached
) {
  return write.apply(key, data, write.encode(init), hint)
}

const list = swrKeys.shoppingList('')
const categories = swrKeys.shoppingCategories('')

const customList = () =>
  create(GetCustomListResponseSchema, {
    items: [
      { id: 'a', name: 'Apples', amount: '1', unit: '' },
      { id: 'm', name: 'Milk', amount: '2', unit: 'L' }
    ]
  })

describe('formatAmount', () => {
  it.each([
    ['2.50', '2.5'],
    ['1.23456', '1.235'],
    ['3', '3'],
    ['0', '0'],
    ['', '0'],
    ['-1', '0']
  ])('%s → %s', (raw, formatted) => {
    expect(formatAmount(raw)).toBe(formatted)
  })
})

describe('shopping list offline writes', () => {
  it('leaves unrelated keys and non-message data untouched', () => {
    const data = customList()
    for (const write of shoppingListWrites) {
      expect(write.apply('/recipes', data, new Uint8Array(), undefined)).toBe(data)
    }
    expect(
      run(deleteShoppingItemWrite, { itemId: 'a' }, { key: list, data: 'not a message' })
    ).toBe('not a message')
  })

  it('adds a created item in name order, idempotently', () => {
    const once = run(
      createShoppingItemWrite,
      { id: 'b', name: 'Bread', amount: '1.50', unit: 'loaf' },
      { key: list, data: customList() }
    )
    const twice = run(
      createShoppingItemWrite,
      { id: 'b', name: 'Bread', amount: '1.50', unit: 'loaf' },
      { key: list, data: once }
    )

    expect(twice).toEqual(once)
    expect(once).toMatchObject({
      items: [{ id: 'a' }, { id: 'b', name: 'Bread', amount: '1.5', unit: 'loaf' }, { id: 'm' }]
    })
  })

  it('edits and deletes items by id', () => {
    const edited = run(
      updateShoppingItemWrite,
      { itemId: 'm', name: 'Butter', amount: '0', unit: 'g' },
      { key: list, data: customList() }
    )
    expect(edited).toMatchObject({
      items: [{ id: 'a' }, { id: 'm', name: 'Butter', amount: '0', unit: 'g' }]
    })

    expect(
      run(deleteShoppingItemWrite, { itemId: 'a' }, { key: list, data: customList() })
    ).toMatchObject({
      items: [{ id: 'm' }]
    })
  })

  it('creates, renames and deletes categories', () => {
    const data = create(ListCategoriesResponseSchema, {
      categories: [{ id: 'p', name: 'Produce' }]
    })

    const created = run(createCategoryWrite, { id: 'd', name: 'Dairy' }, { key: categories, data })
    expect(created).toMatchObject({ categories: [{ id: 'd' }, { id: 'p' }] })

    const renamed = run(
      renameCategoryWrite,
      { id: 'p', name: 'Bakery' },
      { key: categories, data: created }
    )
    expect(renamed).toMatchObject({
      categories: [{ id: 'p', name: 'Bakery' }, { id: 'd' }]
    })

    expect(run(deleteCategoryWrite, { id: 'd' }, { key: categories, data: renamed })).toMatchObject(
      {
        categories: [{ id: 'p' }]
      }
    )
  })

  it('unassigns a deleted category from the item catalog', () => {
    const names = create(ListItemNamesResponseSchema, {
      names: [
        { name: 'milk', categoryId: 'd' },
        { name: 'kiwi', categoryId: 'p' }
      ]
    })
    expect(
      run(deleteCategoryWrite, { id: 'd' }, { key: swrKeys.itemNames, data: names })
    ).toMatchObject({
      names: [
        { name: 'milk', categoryId: '' },
        { name: 'kiwi', categoryId: 'p' }
      ]
    })

    const itemCategories = create(ListItemCategoriesResponseSchema, {
      items: [
        { name: 'milk', categoryId: 'd' },
        { name: 'kiwi', categoryId: 'p' }
      ]
    })
    expect(
      run(deleteCategoryWrite, { id: 'd' }, { key: swrKeys.itemCategories, data: itemCategories })
    ).toMatchObject({ items: [{ name: 'kiwi' }] })
  })

  it('creates, renames and deletes stores', () => {
    const data = create(ListStoresResponseSchema, { stores: [{ id: 'c', name: 'Colruyt' }] })

    const created = run(createStoreWrite, { id: 'a', name: 'Aldi' }, { key: swrKeys.stores, data })
    expect(created).toMatchObject({ stores: [{ id: 'a' }, { id: 'c' }] })

    const renamed = run(
      renameStoreWrite,
      { id: 'a', name: 'Lidl' },
      { key: swrKeys.stores, data: created }
    )
    expect(renamed).toMatchObject({ stores: [{ id: 'c' }, { id: 'a', name: 'Lidl' }] })

    expect(
      run(deleteStoreWrite, { id: 'c' }, { key: swrKeys.stores, data: renamed })
    ).toMatchObject({
      stores: [{ id: 'a' }]
    })
  })

  it('reorders store categories, naming new ones from the hint', () => {
    const key = swrKeys.storeCategories('s1')
    const data = create(GetStoreCategoriesResponseSchema, {
      categories: [
        { id: 'v', name: 'Veg' },
        { id: 'd', name: 'Dairy' }
      ]
    })

    expect(
      run(
        setStoreCategoriesWrite,
        { storeId: 's1', categoryIds: ['d', 'v', 'b', 'x'] },
        {
          key,
          data,
          hint: {
            b: 'Bakery'
          }
        }
      )
    ).toMatchObject({
      categories: [
        { id: 'd', name: 'Dairy' },
        { id: 'v', name: 'Veg' },
        { id: 'b', name: 'Bakery' }
      ]
    })
    expect(run(setStoreCategoriesWrite, { storeId: 's2', categoryIds: [] }, { key, data })).toBe(
      data
    )
    expect(
      run(setStoreCategoriesWrite, { storeId: 's1', categoryIds: ['v'] }, { key, data, hint: null })
    ).toMatchObject({ categories: [{ id: 'v' }] })
  })

  it('sets an item’s category in both catalog views', () => {
    const names = create(ListItemNamesResponseSchema, {
      names: [{ name: 'milk', categoryId: '', excluded: true }]
    })
    expect(
      run(
        setItemCategoryWrite,
        { name: 'milk', categoryId: 'd' },
        { key: swrKeys.itemNames, data: names }
      )
    ).toMatchObject({ names: [{ name: 'milk', categoryId: 'd', excluded: true }] })
    expect(
      run(
        setItemCategoryWrite,
        { name: 'bread', categoryId: 'b' },
        { key: swrKeys.itemNames, data: names }
      )
    ).toMatchObject({
      names: [{ name: 'bread', categoryId: 'b', excluded: false }, { name: 'milk' }]
    })

    const itemCategories = create(ListItemCategoriesResponseSchema, {
      items: [{ name: 'milk', categoryId: 'x' }]
    })
    expect(
      run(
        setItemCategoryWrite,
        { name: 'milk', categoryId: 'd' },
        { key: swrKeys.itemCategories, data: itemCategories }
      )
    ).toMatchObject({ items: [{ name: 'milk', categoryId: 'd' }] })
    expect(
      run(
        setItemCategoryWrite,
        { name: 'milk', categoryId: '' },
        { key: swrKeys.itemCategories, data: itemCategories }
      )
    ).toMatchObject({ items: [] })
  })

  it('flags an item name as excluded', () => {
    const names = create(ListItemNamesResponseSchema, {
      names: [
        { name: 'milk', excluded: false },
        { name: 'kiwi', excluded: false }
      ]
    })
    expect(
      run(
        setItemExcludedWrite,
        { name: 'milk', excluded: true },
        { key: swrKeys.itemNames, data: names }
      )
    ).toMatchObject({
      names: [
        { name: 'milk', excluded: true },
        { name: 'kiwi', excluded: false }
      ]
    })
  })

  it('merges into the canonical of an alias and moves aliases along', () => {
    const names = create(ListItemNamesResponseSchema, {
      names: [
        { name: 'paprika' },
        { name: 'rode paprika', mergedInto: 'paprika' },
        { name: 'groene paprika' },
        { name: 'ui' }
      ]
    })

    // Merging into an alias targets its canonical.
    expect(
      run(
        setItemAliasWrite,
        { name: 'ui', canonical: 'rode paprika' },
        { key: swrKeys.itemNames, data: names }
      )
    ).toMatchObject({ names: [{ mergedInto: '' }, {}, {}, { name: 'ui', mergedInto: 'paprika' }] })

    // Merging a canonical moves its aliases along.
    expect(
      run(
        setItemAliasWrite,
        { name: 'paprika', canonical: 'groene paprika' },
        { key: swrKeys.itemNames, data: names }
      )
    ).toMatchObject({
      names: [
        { name: 'paprika', mergedInto: 'groene paprika' },
        { name: 'rode paprika', mergedInto: 'groene paprika' },
        { name: 'groene paprika', mergedInto: '' },
        { name: 'ui', mergedInto: '' }
      ]
    })
  })

  it('unmerges only the named item', () => {
    const names = create(ListItemNamesResponseSchema, {
      names: [
        { name: 'paprika' },
        { name: 'rode paprika', mergedInto: 'paprika' },
        { name: 'gele paprika', mergedInto: 'paprika' }
      ]
    })
    expect(
      run(setItemAliasWrite, { name: 'rode paprika' }, { key: swrKeys.itemNames, data: names })
    ).toMatchObject({
      names: [
        { name: 'paprika', mergedInto: '' },
        { name: 'rode paprika', mergedInto: '' },
        { name: 'gele paprika', mergedInto: 'paprika' }
      ]
    })
  })

  it('describes each write for the couldn’t-sync list', () => {
    const describe = <I extends DescMessage>(write: OfflineWrite<I>, init: MessageInitShape<I>) =>
      write.describe(write.encode(init))

    expect(describe(createShoppingItemWrite, { name: 'Milk' })).toBe('Add “Milk”')
    expect(describe(updateShoppingItemWrite, { name: 'Milk' })).toBe('Edit “Milk”')
    expect(describe(deleteShoppingItemWrite, {})).toBe('Delete an item')
    expect(describe(createCategoryWrite, { name: 'Dairy' })).toBe('Add category “Dairy”')
    expect(describe(renameCategoryWrite, { name: 'Veg' })).toBe('Rename category to “Veg”')
    expect(describe(deleteCategoryWrite, {})).toBe('Delete a category')
    expect(describe(createStoreWrite, { name: 'Aldi' })).toBe('Add store “Aldi”')
    expect(describe(renameStoreWrite, { name: 'Lidl' })).toBe('Rename store to “Lidl”')
    expect(describe(deleteStoreWrite, {})).toBe('Delete a store')
    expect(describe(setStoreCategoriesWrite, {})).toBe('Reorder store categories')
    expect(describe(setItemCategoryWrite, { name: 'milk' })).toBe('Set the category of “milk”')
    expect(describe(setItemExcludedWrite, { name: 'milk', excluded: true })).toBe('Remove “milk”')
    expect(describe(setItemExcludedWrite, { name: 'milk' })).toBe('Restore “milk”')
    expect(describe(setItemAliasWrite, { name: 'rode ui', canonical: 'ui' })).toBe(
      'Merge “rode ui” into “ui”'
    )
    expect(describe(setItemAliasWrite, { name: 'rode ui' })).toBe('Unmerge “rode ui”')
  })
})
