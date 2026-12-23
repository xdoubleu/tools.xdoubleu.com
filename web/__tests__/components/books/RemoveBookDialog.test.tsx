import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { create, type MessageInitShape } from '@bufbuild/protobuf'
import RemoveBookDialog from '@/components/books/RemoveBookDialog'
import { UserBookSchema, type UserBook } from '@/lib/gen/books/v1/library_pb'

const mockRemoveBook = vi.fn()
const mockMutate = vi.fn()

vi.mock('@/hooks/useBooks', () => ({
  useRemoveBook: () => mockRemoveBook
}))

vi.mock('swr', () => ({
  mutate: (...args: unknown[]) => mockMutate(...args)
}))

function makeUserBook(overrides: MessageInitShape<typeof UserBookSchema> = {}): UserBook {
  return create(UserBookSchema, {
    id: '1',
    bookId: 'book-1',
    status: 'to-read',
    tags: [],
    formats: [],
    addedAt: '2024-01-01T00:00:00Z',
    ...overrides
  })
}

type RenderDialogProps = {
  userBook?: UserBook
  open?: boolean
  onOpenChange?: (open: boolean) => void
  onRemoved?: () => void
  title?: string
}

function renderDialog({
  userBook = makeUserBook(),
  open = true,
  onOpenChange = vi.fn(),
  onRemoved = vi.fn(),
  title = 'My Book'
}: RenderDialogProps = {}) {
  return render(
    <RemoveBookDialog
      userBook={userBook}
      title={title}
      open={open}
      onOpenChange={onOpenChange}
      onRemoved={onRemoved}
    />
  )
}

describe('RemoveBookDialog', () => {
  beforeEach(() => {
    mockRemoveBook.mockReset()
    mockMutate.mockReset()
  })

  it('renders the dialog with the book title when open', () => {
    renderDialog({ title: 'My Book' })
    expect(screen.getByText('Remove from library')).toBeInTheDocument()
    expect(screen.getByText('My Book')).toBeInTheDocument()
  })

  it('does not render content when closed', () => {
    renderDialog({ open: false })
    expect(screen.queryByText('Remove from library')).not.toBeInTheDocument()
  })

  it('calls onOpenChange(false) on cancel', () => {
    const onOpenChange = vi.fn()
    renderDialog({ onOpenChange })
    fireEvent.click(screen.getByText('Cancel'))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('calls removeBook and mutate on confirm', async () => {
    mockRemoveBook.mockResolvedValue({})
    mockMutate.mockResolvedValue(undefined)
    const onOpenChange = vi.fn()
    const onRemoved = vi.fn()
    renderDialog({ onOpenChange, onRemoved })

    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))

    await waitFor(() => expect(mockRemoveBook).toHaveBeenCalledWith('book-1'))
    expect(mockMutate).toHaveBeenCalledWith('/books')
    expect(onOpenChange).toHaveBeenCalledWith(false)
    expect(onRemoved).toHaveBeenCalled()
  })

  it('shows error message when removeBook fails', async () => {
    mockRemoveBook.mockRejectedValue(new Error('network error'))
    renderDialog()

    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))

    await waitFor(() => expect(screen.getByTestId('remove-book-error')).toBeInTheDocument())
    expect(screen.getByRole('alert')).toHaveTextContent('Failed to remove book')
  })

  it('does not show a mark-owned suggestion for a book with own-physical/own-digital tags', () => {
    renderDialog({ userBook: makeUserBook({ tags: ['own-physical'] }) })
    expect(screen.queryByTestId('remove-book-mark-owned-btn')).not.toBeInTheDocument()
  })
})
