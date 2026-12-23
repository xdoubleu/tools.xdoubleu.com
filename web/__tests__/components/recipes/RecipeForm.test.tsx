import { create } from '@bufbuild/protobuf'
import { render, screen, fireEvent, waitFor, within } from '@testing-library/react'
import RecipeForm from '@/components/recipes/RecipeForm'
import { RecipeSchema, IngredientSchema } from '@/lib/gen/recipes/v1/recipes_pb'

const mockCreateRecipe = vi.fn()
const mockUpdateRecipe = vi.fn()

type MockItemName = { name: string; categoryId: string; excluded: boolean }

type MockCategory = { id: string; name: string }

type MockRecipeIngredient = { name: string; unit: string; recipeIds: string[] }

const mockShopping = {
  itemNames: [] as MockItemName[],
  categories: [] as MockCategory[],
  aliases: {} as Record<string, string>,
  units: [] as MockRecipeIngredient[]
}
const mockQueueItemCategory = vi.fn().mockResolvedValue(undefined)
const mockQueueCategory = vi.fn()

vi.mock('@/hooks/useRecipes', () => ({
  useCreateRecipe: () => mockCreateRecipe,
  useUpdateRecipe: () => mockUpdateRecipe
}))

vi.mock('@/hooks/useIngredientCatalog', () => ({
  useItemNames: () => ({ data: { names: mockShopping.itemNames } }),
  useCategories: () => ({ data: { categories: mockShopping.categories } }),
  useItemAliases: () => mockShopping.aliases,
  useIngredientUnits: () => ({ data: { units: mockShopping.units } }),
  queueCategory: (...args: unknown[]) => mockQueueCategory(...args),
  queueItemCategory: (...args: unknown[]) => mockQueueItemCategory(...args)
}))

vi.mock('@/lib/recipes/parseFraction', () => ({
  parseFraction: (s: string) => parseFloat(s) || 0
}))

beforeEach(() => {
  vi.clearAllMocks()
  mockShopping.itemNames = []
  mockShopping.aliases = {}
  mockShopping.units = []
  mockShopping.categories = [
    { id: 'cat-produce', name: 'Produce' },
    { id: 'cat-dairy', name: 'Dairy' }
  ]
})

describe('RecipeForm (new recipe)', () => {
  it('renders form fields for a new recipe', () => {
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)
    expect(screen.getByText('Recipe name')).toBeInTheDocument()
    expect(screen.getByText('Servings')).toBeInTheDocument()
    expect(screen.getByText('Ingredients')).toBeInTheDocument()
    expect(screen.getByText('Steps')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Save Recipe' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeInTheDocument()
  })

  it('names every field, with ingredient rows grouped under their heading', () => {
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)
    expect(screen.getByLabelText('Recipe name')).toHaveAttribute('type', 'text')
    expect(screen.getByLabelText('Servings')).toHaveAttribute('type', 'number')
    expect(screen.getByLabelText('Batch prep servings')).toHaveAccessibleDescription(
      /shopping list buys for this many servings/
    )
    expect(screen.getByLabelText('Steps').tagName).toBe('TEXTAREA')
    const group = within(screen.getByRole('group', { name: 'Ingredients' }))
    expect(group.getByRole('textbox', { name: 'Amount' })).toBeInTheDocument()
    expect(group.getByRole('textbox', { name: 'Unit' })).toBeInTheDocument()
    expect(group.getByRole('textbox', { name: 'Group' })).toBeInTheDocument()
  })

  it('gives the amount and category controls phone-sized tap targets', () => {
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)
    const amount = screen.getByPlaceholderText('e.g. 1/3')
    expect(amount).toHaveClass('min-w-0', 'flex-1', 'sm:w-16', 'sm:flex-none')
    expect(amount).not.toHaveClass('w-16')
    const category = screen.getByRole('combobox', { name: 'Category' })
    expect(category).toHaveClass('w-full', 'sm:w-auto')
  })

  it('calls onCancel when Cancel is clicked', () => {
    const onCancel = vi.fn()
    render(<RecipeForm onSave={vi.fn()} onCancel={onCancel} />)
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(onCancel).toHaveBeenCalled()
  })

  it('calls createRecipe and onSave on submit', async () => {
    const onSave = vi.fn()
    mockCreateRecipe.mockResolvedValue({ id: 'new-id', synced: true })
    render(<RecipeForm onSave={onSave} onCancel={vi.fn()} />)

    const nameInputs = screen.getAllByRole('textbox')
    fireEvent.change(nameInputs[0], { target: { value: 'Pasta' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateRecipe).toHaveBeenCalled()
      expect(onSave).toHaveBeenCalledWith('new-id', true)
    })
  })

  it('stays on the form when the server rejects the recipe', async () => {
    const onSave = vi.fn()
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    mockCreateRecipe.mockRejectedValue(new Error('The server rejected the change'))
    render(<RecipeForm onSave={onSave} onCancel={vi.fn()} />)

    fireEvent.change(screen.getAllByRole('textbox')[0], { target: { value: 'Pasta' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => expect(error).toHaveBeenCalled())
    expect(onSave).not.toHaveBeenCalled()
    error.mockRestore()
  })

  it('submits the servings and steps entered through their labels', async () => {
    mockCreateRecipe.mockResolvedValue({ id: 'new-id', synced: true })
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByLabelText('Servings'), { target: { value: '4' } })
    fireEvent.change(screen.getByLabelText('Steps'), { target: { value: 'Boil\nServe' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateRecipe).toHaveBeenCalledWith(
        expect.objectContaining({ baseServings: 4, steps: ['Boil', 'Serve'] })
      )
    })
  })

  it('sends batchServings when set', async () => {
    mockCreateRecipe.mockResolvedValue({ id: 'new-id', synced: true })
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByPlaceholderText('e.g. 10'), { target: { value: '10' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateRecipe).toHaveBeenCalledWith(expect.objectContaining({ batchServings: 10 }))
    })
  })

  it('omits batchServings when field is empty', async () => {
    mockCreateRecipe.mockResolvedValue({ id: 'new-id', synced: true })
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateRecipe).toHaveBeenCalledWith(
        expect.objectContaining({ batchServings: undefined })
      )
    })
  })

  it('sends the chosen meal type and effort', async () => {
    mockCreateRecipe.mockResolvedValue({ id: 'new-id', synced: true })
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByLabelText('Meal type'), { target: { value: 'light_meal' } })
    fireEvent.change(screen.getByLabelText('Effort'), { target: { value: 'low' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateRecipe).toHaveBeenCalledWith(
        expect.objectContaining({ mealType: 'light_meal', effort: 'low' })
      )
    })
  })

  it('sends isDraft when the Draft box is checked', async () => {
    mockCreateRecipe.mockResolvedValue({ id: 'new-id', synced: true })
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.click(screen.getByLabelText('Draft'))
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateRecipe).toHaveBeenCalledWith(expect.objectContaining({ isDraft: true }))
    })
  })

  it('defaults isDraft to false for a new recipe', async () => {
    mockCreateRecipe.mockResolvedValue({ id: 'new-id', synced: true })
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateRecipe).toHaveBeenCalledWith(expect.objectContaining({ isDraft: false }))
    })
  })

  it('adds a new ingredient row when Add ingredient clicked', () => {
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)
    const initialRows = screen.getAllByPlaceholderText('Name')
    fireEvent.click(screen.getByRole('button', { name: 'Add ingredient' }))
    const afterRows = screen.getAllByPlaceholderText('Name')
    expect(afterRows.length).toBe(initialRows.length + 1)
  })

  it('removes an ingredient row when Remove clicked', () => {
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)
    // A second row makes Remove appear.
    fireEvent.click(screen.getByRole('button', { name: 'Add ingredient' }))
    const removeButtons = screen.getAllByRole('button', { name: /^Remove ingredient/ })
    expect(removeButtons.length).toBe(2)
    fireEvent.click(removeButtons[0])
    expect(screen.getAllByPlaceholderText('Name')).toHaveLength(1)
  })

  it('suggests known ingredient names and auto-fills the category on selection', () => {
    mockShopping.itemNames = [
      { name: 'tomato', categoryId: 'cat-produce', excluded: false },
      { name: 'milk', categoryId: 'cat-dairy', excluded: false }
    ]
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'tom' } })
    expect(screen.getByText('tomato')).toBeInTheDocument()
    expect(screen.queryByText('milk')).not.toBeInTheDocument()

    fireEvent.mouseDown(screen.getByText('tomato'))

    const nameInput = screen.getByLabelText('Name') as HTMLInputElement
    expect(nameInput.value).toBe('tomato')
    expect((screen.getByLabelText('Category') as HTMLSelectElement).value).toBe('cat-produce')
  })

  it('assigns a selected existing category to a new ingredient on save', async () => {
    mockCreateRecipe.mockResolvedValue({ id: 'r-9', synced: true })
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'carrot' } })
    fireEvent.change(screen.getByLabelText('Category'), { target: { value: 'cat-produce' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => expect(mockQueueItemCategory).toHaveBeenCalledWith('carrot', 'cat-produce'))
  })

  it('creates a new category inline and assigns it on save', async () => {
    mockCreateRecipe.mockResolvedValue({ id: 'r-9', synced: true })
    mockQueueCategory.mockResolvedValue('cat-bakery')
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'eggs' } })
    fireEvent.change(screen.getByLabelText('Category'), { target: { value: '__new__' } })
    fireEvent.change(screen.getByLabelText('New category name'), { target: { value: 'Bakery' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockQueueCategory).toHaveBeenCalledWith('Bakery', mockShopping.categories)
      expect(mockQueueItemCategory).toHaveBeenCalledWith('eggs', 'cat-bakery')
    })
  })

  it('does not re-write a category that already matches the catalog', async () => {
    mockShopping.itemNames = [{ name: 'tomato', categoryId: 'cat-produce', excluded: false }]
    mockCreateRecipe.mockResolvedValue({ id: 'r-9', synced: true })
    render(<RecipeForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'tom' } })
    fireEvent.mouseDown(screen.getByText('tomato'))
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => expect(mockCreateRecipe).toHaveBeenCalled())
    expect(mockQueueItemCategory).not.toHaveBeenCalled()
  })
})

describe('RecipeForm (edit recipe)', () => {
  const existingRecipe = create(RecipeSchema, {
    id: 'r-1',
    name: 'Spaghetti',
    instructions: 'Boil water\nCook pasta',
    baseServings: 4,
    batchServings: 8,
    isDraft: true,
    ingredients: [create(IngredientSchema, { name: 'pasta', amount: 200, unit: 'g' })]
  })

  it('pre-fills fields from existing recipe including batchServings', () => {
    render(<RecipeForm recipe={existingRecipe} onSave={vi.fn()} onCancel={vi.fn()} />)
    const nameInputEl = screen.getAllByRole('textbox')[0]
    if (!(nameInputEl instanceof HTMLInputElement)) throw new Error('expected HTMLInputElement')
    expect(nameInputEl.value).toBe('Spaghetti')
    expect(screen.getByDisplayValue('pasta')).toBeInTheDocument()
    expect(screen.getByDisplayValue('8')).toBeInTheDocument()
    expect(screen.getByLabelText('Draft')).toBeChecked()
  })

  it('pre-fills and sends the or-group of an ingredient', async () => {
    mockUpdateRecipe.mockResolvedValue({})
    const recipe = create(RecipeSchema, {
      id: 'r2',
      name: 'Bowl',
      baseServings: 2,
      ingredients: [
        create(IngredientSchema, { name: 'rice', amount: 200, unit: 'g', alternativeGroup: 'base' })
      ]
    })
    render(<RecipeForm recipe={recipe} onSave={vi.fn()} onCancel={vi.fn()} />)

    expect(screen.getByRole('textbox', { name: 'Alternative group' })).toHaveValue('base')
    fireEvent.change(screen.getByRole('textbox', { name: 'Alternative group' }), {
      target: { value: 'carb' }
    })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockUpdateRecipe).toHaveBeenCalledWith(
        expect.objectContaining({ ingredientAlternativeGroups: ['carb'] })
      )
    })
  })

  it('sends updated isDraft on submit', async () => {
    mockUpdateRecipe.mockResolvedValue({})
    render(<RecipeForm recipe={existingRecipe} onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.click(screen.getByLabelText('Draft'))
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockUpdateRecipe).toHaveBeenCalledWith(expect.objectContaining({ isDraft: false }))
    })
  })

  it('warns about a unit other recipes of a merged name do not use', () => {
    mockShopping.aliases = { pasta: 'spaghetti' }
    mockShopping.units = [
      { name: 'spaghetti', unit: 'pak', recipeIds: ['r-2'] },
      { name: 'spaghetti', unit: 'g', recipeIds: ['r-1'] }
    ]
    render(<RecipeForm recipe={existingRecipe} onSave={vi.fn()} onCancel={vi.fn()} />)
    // Its own "g" doesn't count as another recipe's unit.
    expect(screen.getByText('Other recipes use pasta in: pak')).toBeInTheDocument()

    fireEvent.change(screen.getByPlaceholderText('Unit'), { target: { value: 'Pak ' } })
    expect(screen.queryByText(/Other recipes use/)).not.toBeInTheDocument()
  })

  it('still saves with a unit warning showing', async () => {
    mockShopping.units = [{ name: 'pasta', unit: '', recipeIds: ['r-2'] }]
    mockUpdateRecipe.mockResolvedValue({})
    render(<RecipeForm recipe={existingRecipe} onSave={vi.fn()} onCancel={vi.fn()} />)
    expect(screen.getByText('Other recipes use pasta in: no unit')).toBeInTheDocument()

    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)
    await waitFor(() => expect(mockUpdateRecipe).toHaveBeenCalled())
  })

  it('pre-fills the ingredient category from the catalog', async () => {
    mockShopping.itemNames = [{ name: 'pasta', categoryId: 'cat-dairy', excluded: false }]
    render(<RecipeForm recipe={existingRecipe} onSave={vi.fn()} onCancel={vi.fn()} />)
    await waitFor(() =>
      expect((screen.getByLabelText('Category') as HTMLSelectElement).value).toBe('cat-dairy')
    )
  })

  it('sends updated batchServings on submit', async () => {
    const onSave = vi.fn()
    mockUpdateRecipe.mockResolvedValue({})
    render(<RecipeForm recipe={existingRecipe} onSave={onSave} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByPlaceholderText('e.g. 10'), { target: { value: '12' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockUpdateRecipe).toHaveBeenCalledWith(expect.objectContaining({ batchServings: 12 }))
    })
  })

  it('clears batchServings when field is emptied', async () => {
    const onSave = vi.fn()
    mockUpdateRecipe.mockResolvedValue({})
    render(<RecipeForm recipe={existingRecipe} onSave={onSave} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByPlaceholderText('e.g. 10'), { target: { value: '' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockUpdateRecipe).toHaveBeenCalledWith(
        expect.objectContaining({ batchServings: undefined })
      )
    })
  })

  it('calls updateRecipe and onSave on submit', async () => {
    const onSave = vi.fn()
    mockUpdateRecipe.mockResolvedValue({})
    render(<RecipeForm recipe={existingRecipe} onSave={onSave} onCancel={vi.fn()} />)
    fireEvent.submit(screen.getByRole('button', { name: 'Save Recipe' }).closest('form')!)

    await waitFor(() => {
      expect(mockUpdateRecipe).toHaveBeenCalled()
      expect(onSave).toHaveBeenCalledWith('r-1', true)
    })
  })
})
