import { render, screen, fireEvent, waitFor } from '@testing-library/react'

import { enqueueWrite } from '@/lib/offline/outbox'
import {
  createCategoryWrite,
  createShoppingItemWrite,
  deleteShoppingItemWrite,
  setItemCategoryWrite,
  updateShoppingItemWrite
} from '@/lib/shoppinglist/offlineWrites'

type MockMealExportData = { items: unknown[] }

type MockMealExport = { data: MockMealExportData; isLoading: boolean }

// Mutable meal-plan mock state (mock-prefixed for vi.mock); reset per test.
let mockMealExport: MockMealExport = {
  data: { items: [] },
  isLoading: false
}
let mockListLoading = false
let mockListError: Error | undefined

type MockPlanGroupsData = { groups: unknown[] }

type MockPlanGroups = { data: MockPlanGroupsData }
let mockPlanGroups: MockPlanGroups = { data: { groups: [] } }
let mockAliases: Record<string, string> = {}

type MockItemCategory = { name: string; categoryId: string }
let mockItemCategories: MockItemCategory[] = []

vi.mock('@/hooks/useShoppingList', () => ({
  useCustomList: () => ({
    data: mockListError
      ? undefined
      : {
          items: [
            { id: 'i1', name: 'Milk', amount: '1', unit: 'L' },
            { id: 'i2', name: 'Eggs ', amount: '6', unit: '' },
            { id: 'i3', name: 'Salt', amount: '1', unit: '' }
          ]
        },
    error: mockListError,
    isLoading: mockListLoading
  }),
  useAllMealPlanExportItems: () => mockMealExport,
  useAllPlanIngredientGroups: () => mockPlanGroups,
  useStores: () => ({ data: { stores: [] }, isLoading: false }),
  useStoreCategories: () => ({ data: undefined, isLoading: false })
}))
vi.mock('@/hooks/useIngredientCatalog', () => ({
  useCategories: () => ({
    data: {
      categories: [
        { id: 'cat-produce', name: 'Produce' },
        { id: 'cat-dairy', name: 'Dairy' }
      ]
    }
  }),
  useItemCategories: () => ({ data: { items: mockItemCategories }, isLoading: false }),
  useItemAliases: () => mockAliases
}))

vi.mock('@/lib/offline/outbox', () => ({
  enqueueWrite: vi.fn().mockResolvedValue(undefined)
}))

const enqueue = vi.mocked(enqueueWrite)
const uuid = expect.stringMatching(/^[0-9a-f-]{36}$/)

import ShoppingListPageClient from '@/components/shoppinglist/ShoppingListPageClient'

beforeEach(() => {
  vi.clearAllMocks()
  mockMealExport = { data: { items: [] }, isLoading: false }
  mockPlanGroups = { data: { groups: [] } }
  mockListLoading = false
  mockListError = undefined
  mockAliases = {}
  mockItemCategories = []
})

describe('ShoppingListPageClient load states', () => {
  it('shows an error, not an empty list, when the list fails to load', () => {
    mockListError = new Error('nope')
    render(<ShoppingListPageClient />)
    expect(screen.getByRole('alert')).toHaveTextContent('Failed to load shopping list.')
    expect(screen.queryByText(/No items yet/)).not.toBeInTheDocument()
  })
})

describe('ShoppingListPageClient grouping', () => {
  it('groups by catalog order, trims item names and files the rest under Other', () => {
    mockItemCategories = [
      { name: ' MILK ', categoryId: 'cat-dairy' },
      { name: 'eggs', categoryId: 'cat-produce' }
    ]
    render(<ShoppingListPageClient />)
    expect(screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual([
      'Produce',
      'Dairy',
      'Other'
    ])
    expect(screen.getByRole('region', { name: 'Produce' })).toHaveTextContent('6 Eggs')
    expect(screen.getByRole('region', { name: 'Dairy' })).toHaveTextContent('1 L Milk')
    expect(screen.getByRole('region', { name: 'Other' })).toHaveTextContent('Salt')
  })

  it('shows no headings while nothing is categorised', () => {
    render(<ShoppingListPageClient />)
    expect(screen.queryByRole('region', { name: 'Other' })).not.toBeInTheDocument()
  })
})

describe('ShoppingPage add form', () => {
  it('only enables Add for a non-blank name', () => {
    render(<ShoppingListPageClient />)
    const add = screen.getByRole('button', { name: 'Add' })
    const name = screen.getByRole('textbox', { name: 'New item name' })
    expect(add).toBeDisabled()
    fireEvent.change(name, { target: { value: '   ' } })
    expect(add).toBeDisabled()
    fireEvent.change(name, { target: { value: 'Tea' } })
    expect(add).toBeEnabled()
  })

  it('disables Add while the write is queued', async () => {
    const gate = Promise.withResolvers<Awaited<ReturnType<typeof enqueueWrite>>>()
    enqueue.mockReturnValueOnce(gate.promise)
    render(<ShoppingListPageClient />)
    fireEvent.change(screen.getByRole('textbox', { name: 'New item name' }), {
      target: { value: 'Tea' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))
    await waitFor(() => expect(screen.getByRole('button', { name: 'Add' })).toBeDisabled())
    gate.resolve(Object.create(null))
    await waitFor(() => expect(screen.getByRole('button', { name: 'Add' })).toBeDisabled())
  })

  it('sends the amount and unit from Details', async () => {
    render(<ShoppingListPageClient />)
    fireEvent.change(screen.getByRole('textbox', { name: 'New item name' }), {
      target: { value: 'Rice' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Details' }))
    fireEvent.change(screen.getByLabelText('New item amount'), { target: { value: '2' } })
    fireEvent.change(screen.getByLabelText('New item unit'), { target: { value: 'kg' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))
    await waitFor(() =>
      expect(enqueue).toHaveBeenCalledWith(createShoppingItemWrite, {
        id: uuid,
        name: 'Rice',
        amount: '2',
        unit: 'kg'
      })
    )
  })

  it('keeps amount, unit and category behind Details', () => {
    render(<ShoppingListPageClient />)
    const details = screen.getByRole('button', { name: 'Details' })
    expect(details).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByLabelText('New item amount')).not.toBeInTheDocument()
    fireEvent.click(details)
    expect(details).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByLabelText('New item amount')).toBeInTheDocument()
    expect(screen.getByLabelText('New item unit')).toBeInTheDocument()
    expect(screen.queryByLabelText('New category name')).not.toBeInTheDocument()
    fireEvent.click(details)
    expect(screen.queryByLabelText('New item unit')).not.toBeInTheDocument()
  })

  it('assigns the chosen category to the catalog on add', async () => {
    render(<ShoppingListPageClient />)

    fireEvent.change(screen.getByRole('textbox', { name: 'New item name' }), {
      target: { value: 'Apples' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Details' }))
    fireEvent.change(screen.getByLabelText('Category'), { target: { value: 'cat-produce' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))

    await waitFor(() =>
      expect(enqueue).toHaveBeenCalledWith(setItemCategoryWrite, {
        name: 'Apples',
        categoryId: 'cat-produce'
      })
    )
    expect(enqueue).toHaveBeenCalledWith(createShoppingItemWrite, {
      id: uuid,
      name: 'Apples',
      amount: '0',
      unit: ''
    })
  })

  it('skips the catalog write when no category is chosen', async () => {
    render(<ShoppingListPageClient />)

    fireEvent.change(screen.getByPlaceholderText('Item name'), { target: { value: 'Bread' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))

    await waitFor(() => expect(screen.getByPlaceholderText('Item name')).toHaveValue(''))
    expect(enqueue).toHaveBeenCalledTimes(1)
    expect(enqueue).toHaveBeenCalledWith(createShoppingItemWrite, expect.anything())
  })

  it('creates a new category inline and assigns it on add', async () => {
    render(<ShoppingListPageClient />)

    fireEvent.change(screen.getByPlaceholderText('Item name'), { target: { value: 'Kiwi' } })
    fireEvent.click(screen.getByRole('button', { name: 'Details' }))
    fireEvent.change(screen.getByLabelText('Category'), { target: { value: '__new__' } })
    fireEvent.change(screen.getByLabelText('New category name'), { target: { value: 'Fruit' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))

    await waitFor(() =>
      expect(enqueue).toHaveBeenCalledWith(setItemCategoryWrite, { name: 'Kiwi', categoryId: uuid })
    )
    const created: unknown = enqueue.mock.calls.find(([w]) => w === createCategoryWrite)?.[1]
    const assigned: unknown = enqueue.mock.calls.find(([w]) => w === setItemCategoryWrite)?.[1]
    expect(created).toEqual({ id: uuid, name: 'Fruit' })
    // The item's category is the client id just queued.
    expect(created).toHaveProperty('id', Reflect.get(Object(assigned), 'categoryId'))
  })

  it('reuses an existing category typed as new', async () => {
    render(<ShoppingListPageClient />)

    fireEvent.change(screen.getByPlaceholderText('Item name'), { target: { value: 'Pear' } })
    fireEvent.click(screen.getByRole('button', { name: 'Details' }))
    fireEvent.change(screen.getByLabelText('Category'), { target: { value: '__new__' } })
    fireEvent.change(screen.getByLabelText('New category name'), { target: { value: 'produce' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))

    await waitFor(() =>
      expect(enqueue).toHaveBeenCalledWith(setItemCategoryWrite, {
        name: 'Pear',
        categoryId: 'cat-produce'
      })
    )
    expect(enqueue).not.toHaveBeenCalledWith(createCategoryWrite, expect.anything())
  })
})

describe('ShoppingPage edit', () => {
  it('queues an update of a custom item', async () => {
    render(<ShoppingListPageClient />)

    fireEvent.click(screen.getByRole('button', { name: /Edit Milk/ }))
    fireEvent.change(screen.getByLabelText('Item name'), { target: { value: 'Oat Milk' } })
    fireEvent.change(screen.getByLabelText('Amount'), { target: { value: '2' } })
    fireEvent.change(screen.getByLabelText('Unit'), { target: { value: 'cartons' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(enqueue).toHaveBeenCalledWith(updateShoppingItemWrite, {
        itemId: 'i1',
        name: 'Oat Milk',
        amount: '2',
        unit: 'cartons'
      })
    )
  })

  it('queues a delete of a custom item', async () => {
    render(<ShoppingListPageClient />)

    fireEvent.click(screen.getByRole('button', { name: /Remove Milk/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))

    await waitFor(() =>
      expect(enqueue).toHaveBeenCalledWith(deleteShoppingItemWrite, { itemId: 'i1' })
    )
  })
})

describe('ShoppingPage meal-plan section', () => {
  it('shows meal-plan items read-only (no edit/delete controls)', () => {
    mockMealExport = {
      data: {
        items: [
          { name: 'garlic', amount: '2', unit: 'cloves', recipeName: 'Pasta', groupName: 'Sauce' }
        ]
      },
      isLoading: false
    }
    render(<ShoppingListPageClient />)

    expect(screen.getByText('From meal plans')).toBeInTheDocument()
    expect(screen.getByText(/2 cloves garlic/)).toBeInTheDocument()
    // The custom item still has an Edit button; the meal-plan item never does.
    expect(screen.queryByRole('button', { name: /Edit garlic/ })).not.toBeInTheDocument()
  })

  it('hides the meal-plan section when there are no meal-plan items', () => {
    render(<ShoppingListPageClient />)
    expect(screen.queryByText('From meal plans')).not.toBeInTheDocument()
  })

  it('renders the ingredient-group filter and toggles a group off', () => {
    mockPlanGroups = { data: { groups: [{ recipeName: 'Pasta', groupName: 'Sauce' }] } }
    render(<ShoppingListPageClient />)

    expect(screen.getByRole('heading', { name: 'Include ingredient groups' })).toBeInTheDocument()
    const toggle = screen.getByRole('button', { name: 'Sauce (Pasta)' })
    expect(toggle).toHaveAttribute('aria-pressed', 'true')
    fireEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-pressed', 'false')
  })

  it('hides the group filter when no ingredient groups exist', () => {
    render(<ShoppingListPageClient />)
    expect(screen.queryByText('Include ingredient groups')).not.toBeInTheDocument()
  })

  it('opens the export dialog (store-only) with the meal items passed in', () => {
    mockMealExport = {
      data: {
        items: [
          { name: 'garlic', amount: '2', unit: 'cloves', recipeName: 'Pasta', groupName: 'Sauce' }
        ]
      },
      isLoading: false
    }
    render(<ShoppingListPageClient />)

    fireEvent.click(screen.getByRole('button', { name: 'Export' }))
    expect(screen.getByText('Export shopping list')).toBeInTheDocument()
    expect(screen.getByText('Order by store (optional)')).toBeInTheDocument()
    expect(screen.queryByText('Include ingredient groups')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(screen.queryByText('Export shopping list')).not.toBeInTheDocument()
  })

  it('exports a merged custom item under its canonical name, keeping the typed name in the list', () => {
    mockAliases = { milk: 'melk' }
    mockMealExport = {
      data: { items: [{ name: 'melk', amount: '2', unit: 'L', recipeName: 'Pap' }] },
      isLoading: false
    }
    render(<ShoppingListPageClient />)

    expect(screen.getByText(/1 L Milk/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Export' }))
    expect(screen.getByText(/3 L melk/)).toBeInTheDocument()
  })
})

describe('ShoppingPage header and loading', () => {
  it('links to settings from the page header', () => {
    render(<ShoppingListPageClient />)
    expect(screen.getByRole('heading', { level: 1, name: 'Shopping list' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Settings' })).toHaveAttribute(
      'href',
      '/shoppinglist/settings'
    )
  })

  it('shows a loading state while the list loads', () => {
    mockListLoading = true
    render(<ShoppingListPageClient />)
    expect(screen.getByRole('status')).toHaveTextContent('Loading…')
  })
})
