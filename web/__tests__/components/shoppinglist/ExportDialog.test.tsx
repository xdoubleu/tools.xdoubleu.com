import type React from 'react'
import { render, screen, fireEvent, act } from '@testing-library/react'
import ExportDialog from '@/components/shoppinglist/ExportDialog'
import type { ShoppingItem } from '@/lib/shoppinglist/shoppingExport'

vi.mock('@/hooks/useShoppingList', () => ({
  useStores: () => ({
    data: { stores: [{ id: 'store-1', name: 'Colruyt' }] },
    isLoading: false
  }),
  useStoreCategories: (storeId: string) => ({
    data: storeId
      ? {
          categories: [
            { id: 'cat-veg', name: 'Vegetables' },
            { id: 'cat-dairy', name: 'Dairy' }
          ]
        }
      : undefined,
    isLoading: false
  })
}))
vi.mock('@/hooks/useIngredientCatalog', () => ({
  useItemCategories: () => ({
    data: {
      items: [
        { name: 'milk', categoryId: 'cat-dairy' },
        // cat-frozen is a real category, but store-1 does not order it
        { name: 'icecream', categoryId: 'cat-frozen' }
      ]
    },
    isLoading: false
  })
}))

const customItems: ShoppingItem[] = [{ id: 'c1', amount: '1', unit: 'L', name: 'milk' }]
const mealItems: ShoppingItem[] = [
  { name: 'garlic', amount: '2', unit: 'cloves', recipeName: 'Pasta', groupName: 'Sauce' }
]

const renderDialog = (props: Partial<React.ComponentProps<typeof ExportDialog>> = {}) =>
  render(
    <ExportDialog customItems={customItems} mealItems={mealItems} onClose={vi.fn()} {...props} />
  )

beforeEach(() => {
  Object.defineProperty(navigator, 'clipboard', {
    value: { writeText: vi.fn().mockResolvedValue(undefined) },
    writable: true,
    configurable: true
  })
  Object.defineProperty(navigator, 'share', {
    value: undefined,
    writable: true,
    configurable: true
  })
})

describe('ExportDialog', () => {
  it('opens as a wide bottom sheet', () => {
    renderDialog()
    expect(screen.getByRole('dialog')).toHaveClass('rounded-t-2xl', 'sm:max-w-lg')
  })

  it('renders export buttons', () => {
    renderDialog()
    expect(screen.getByRole('button', { name: /Copy to Clipboard/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Share to Apple Notes/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Download .txt/ })).toBeInTheDocument()
  })

  it('shows the passed-in meal plan items in the export preview', () => {
    renderDialog()
    expect(screen.getByText(/2 cloves garlic/)).toBeInTheDocument()
  })

  it('no longer renders the ingredient-group exclusion controls', () => {
    renderDialog()
    expect(screen.queryByText('Exclude ingredient groups')).not.toBeInTheDocument()
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
  })

  it('shows the ingredient group name in the origin label in the preview', () => {
    renderDialog({ customItems: [] })
    expect(screen.getByText(/Pasta \[Sauce\]/)).toBeInTheDocument()
  })

  it('renders store selector with options', () => {
    renderDialog()
    expect(screen.getByRole('option', { name: 'Colruyt' })).toBeInTheDocument()
  })

  it('groups items by store aisle order when a store is selected', () => {
    renderDialog()
    fireEvent.change(screen.getByLabelText('Order by store (optional)'), {
      target: { value: 'store-1' }
    })
    expect(screen.getByText('Grouped by store aisle')).toBeInTheDocument()
    expect(screen.getByText('Dairy')).toBeInTheDocument()
    expect(screen.getByText(/1 L milk/)).toBeInTheDocument()
  })

  it('warns when items have no category assigned for the selected store', () => {
    renderDialog()
    fireEvent.change(screen.getByLabelText('Order by store (optional)'), {
      target: { value: 'store-1' }
    })
    // Exactly one item, so it must read "1 item has".
    expect(
      screen.getByText('1 item has no category assigned and will appear under "Other".')
    ).toBeInTheDocument()
  })

  it('warns when an item has a category the selected store does not order', () => {
    const items: ShoppingItem[] = [
      ...customItems,
      { id: 'c2', amount: '1', unit: 'tub', name: 'icecream' }
    ]
    renderDialog({ customItems: items })
    fireEvent.change(screen.getByLabelText('Order by store (optional)'), {
      target: { value: 'store-1' }
    })
    // icecream → cat-frozen, which store-1 does not order
    expect(screen.getByText(/this store doesn.t order/)).toBeInTheDocument()
  })

  it('does not show store-coverage warnings until a store is selected', () => {
    renderDialog()
    expect(screen.queryByText(/no category assigned/)).not.toBeInTheDocument()
    expect(screen.queryByText(/this store doesn.t order/)).not.toBeInTheDocument()
  })

  it('copies grouped output to clipboard when a store is selected', async () => {
    renderDialog()
    fireEvent.change(screen.getByLabelText('Order by store (optional)'), {
      target: { value: 'store-1' }
    })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Copy to Clipboard/ }))
    })
    // milk → Dairy; garlic → Other (not in nameToCategoryId)
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith(
      expect.stringContaining('Dairy:\n1 L - milk')
    )
  })

  it('calls onClose when close button is clicked', () => {
    const onClose = vi.fn()
    renderDialog({ onClose })
    fireEvent.click(screen.getByRole('button', { name: /Close/ }))
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('calls onClose when Escape is pressed', () => {
    const onClose = vi.fn()
    renderDialog({ onClose })
    fireEvent.keyDown(document, { key: 'Escape', code: 'Escape' })
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('Copy to Clipboard calls navigator.clipboard.writeText', async () => {
    renderDialog()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Copy to Clipboard/ }))
    })
    expect(navigator.clipboard.writeText).toHaveBeenCalled()
  })

  it('Share to Apple Notes falls back to clipboard when navigator.share is absent', async () => {
    renderDialog()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Share to Apple Notes/ }))
    })
    expect(navigator.clipboard.writeText).toHaveBeenCalled()
  })

  it('Share to Apple Notes calls navigator.share when available', async () => {
    const mockShare = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'share', {
      value: mockShare,
      writable: true,
      configurable: true
    })
    renderDialog()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Share to Apple Notes/ }))
    })
    expect(mockShare).toHaveBeenCalled()
  })

  it('Share to Apple Notes does not throw when user cancels the share sheet', async () => {
    const abortError = new DOMException('Share cancelled', 'AbortError')
    const mockShare = vi.fn().mockRejectedValue(abortError)
    Object.defineProperty(navigator, 'share', {
      value: mockShare,
      writable: true,
      configurable: true
    })
    renderDialog()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Share to Apple Notes/ }))
    })
    expect(mockShare).toHaveBeenCalled()
  })

  it('Download .txt triggers file download', () => {
    const mockClick = vi.fn()
    renderDialog()
    const mockAppendChild = vi.spyOn(document.body, 'appendChild').mockImplementation(vi.fn())
    const mockRemoveChild = vi.spyOn(document.body, 'removeChild').mockImplementation(vi.fn())
    const realCreate = document.createElement.bind(document)
    vi.spyOn(document, 'createElement').mockImplementation((tag: string) => {
      if (tag === 'a') {
        const el = realCreate('a')
        el.click = mockClick
        return el
      }
      return realCreate(tag)
    })
    fireEvent.click(screen.getByRole('button', { name: /Download .txt/ }))
    expect(mockClick).toHaveBeenCalled()
    mockAppendChild.mockRestore()
    mockRemoveChild.mockRestore()
    vi.restoreAllMocks()
  })
})
