import { create } from '@bufbuild/protobuf'
import { render, screen, fireEvent, waitFor, within } from '@testing-library/react'
import LearningPathForm from '@/components/learningpaths/LearningPathForm'
import {
  LearningPathSchema,
  ModuleSchema,
  ItemSchema,
  ResourceSchema
} from '@/lib/gen/learningpaths/v1/learningpaths_pb'

const mockCreateLearningPath = vi.fn()
const mockUpdateLearningPath = vi.fn()

vi.mock('@/hooks/useLearningPaths', () => ({
  useCreateLearningPath: () => mockCreateLearningPath,
  useUpdateLearningPath: () => mockUpdateLearningPath
}))

type MockResourceLinkPickerLinkedBook = { id: string; title: string }

type MockResourceLinkPickerProps = {
  linkedBook?: MockResourceLinkPickerLinkedBook
  linkedFeedItem?: MockResourceLinkPickerLinkedBook
  onLinkBook: (v: MockResourceLinkPickerLinkedBook) => void
  onLinkFeedItem: (v: MockResourceLinkPickerLinkedBook) => void
  onUnlink: () => void
}

type BookLinkSearchProps = { onPick: (v: MockResourceLinkPickerLinkedBook) => void }

// Thin stand-in so the form's link/unlink wiring can be tested without
// driving the picker's search UI (covered by its own tests).
vi.mock('@/components/learningpaths/ResourceLinkPicker', () => {
  const MockResourceLinkPicker = (props: MockResourceLinkPickerProps) => (
    <div>
      {props.linkedBook && <span>Linked book: {props.linkedBook.title}</span>}
      {props.linkedFeedItem && <span>Linked feed item: {props.linkedFeedItem.title}</span>}
      <button type="button" onClick={() => props.onLinkBook({ id: 'b1', title: 'Dune' })}>
        Mock link book
      </button>
      <button type="button" onClick={() => props.onLinkFeedItem({ id: 'f1', title: 'An Article' })}>
        Mock link feed item
      </button>
      <button type="button" onClick={props.onUnlink}>
        Mock unlink
      </button>
    </div>
  )
  return {
    __esModule: true,
    default: MockResourceLinkPicker,
    BookLinkSearch: ({ onPick }: BookLinkSearchProps) => (
      <button type="button" onClick={() => onPick({ id: 'b1', title: 'Dune' })}>
        Mock pick item book
      </button>
    )
  }
})

beforeEach(() => vi.clearAllMocks())

describe('LearningPathForm (new)', () => {
  it('renders empty form fields', () => {
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)
    expect(screen.getByText('Title')).toBeInTheDocument()
    expect(screen.getByText('Goal')).toBeInTheDocument()
    expect(screen.getByText('Recurring routine')).toBeInTheDocument()
    expect(screen.getByText('Modules')).toBeInTheDocument()
    expect(screen.getByText('Resources')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Save learning path' })).toBeInTheDocument()
  })

  it('names the module, item and resource fields within their groups', () => {
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)
    const modules = within(screen.getByRole('group', { name: 'Modules' }))
    expect(modules.getByRole('textbox', { name: 'Module 1 title' })).toBeInTheDocument()
    expect(modules.getByRole('textbox', { name: 'Item type' })).toBeInTheDocument()
    expect(modules.getByRole('textbox', { name: 'Item description' })).toBeInTheDocument()
    const resources = within(screen.getByRole('group', { name: 'Resources' }))
    expect(resources.getByRole('textbox', { name: 'Resource 1' })).toBeInTheDocument()
  })

  it('disables Save and Cancel with a pending label while saving', async () => {
    let resolve: (v: unknown) => void = () => {}
    mockCreateLearningPath.mockReturnValue(new Promise((r) => (resolve = r)))
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)
    fireEvent.submit(screen.getByRole('button', { name: 'Save learning path' }).closest('form')!)
    expect(await screen.findByRole('button', { name: 'Saving…' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeDisabled()
    resolve({ learningPath: { id: 'x' } })
  })

  it('calls onCancel when Cancel is clicked', () => {
    const onCancel = vi.fn()
    render(<LearningPathForm onSave={vi.fn()} onCancel={onCancel} />)
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(onCancel).toHaveBeenCalled()
  })

  it('adds and removes a module', () => {
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Add Module' }))
    expect(screen.getAllByPlaceholderText('Module title (e.g. Month 1)')).toHaveLength(2)
    fireEvent.click(screen.getAllByRole('button', { name: 'Remove module' })[0])
    expect(screen.getAllByPlaceholderText('Module title (e.g. Month 1)')).toHaveLength(1)
  })

  it('adds and removes an item within a module', () => {
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Add Item' }))
    expect(screen.getAllByPlaceholderText('Description')).toHaveLength(2)
    fireEvent.click(screen.getAllByRole('button', { name: 'Remove item' })[0])
    expect(screen.getAllByPlaceholderText('Description')).toHaveLength(1)
  })

  it('adds and removes a resource', () => {
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Add Resource' }))
    expect(screen.getAllByPlaceholderText('e.g. Book: The Go Programming Language')).toHaveLength(2)
    fireEvent.click(screen.getAllByRole('button', { name: 'Remove resource' })[0])
    expect(screen.getAllByPlaceholderText('e.g. Book: The Go Programming Language')).toHaveLength(1)
  })

  it('links a book to a resource and submits its id', async () => {
    const onSave = vi.fn()
    mockCreateLearningPath.mockResolvedValue({ learningPath: { id: 'new-id' } })
    render(<LearningPathForm onSave={onSave} onCancel={vi.fn()} />)

    fireEvent.click(screen.getByRole('button', { name: 'Mock link book' }))
    expect(screen.getByText('Linked book: Dune')).toBeInTheDocument()

    fireEvent.submit(screen.getByRole('button', { name: 'Save learning path' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateLearningPath).toHaveBeenCalledWith(
        expect.objectContaining({
          resources: [expect.objectContaining({ text: '', linkedBookId: 'b1' })]
        })
      )
      expect(onSave).toHaveBeenCalledWith('new-id')
    })
  })

  it('links a feed item, which clears a previously linked book on the same resource', () => {
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.click(screen.getByRole('button', { name: 'Mock link book' }))
    expect(screen.getByText('Linked book: Dune')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Mock link feed item' }))
    expect(screen.getByText('Linked feed item: An Article')).toBeInTheDocument()
    expect(screen.queryByText('Linked book: Dune')).not.toBeInTheDocument()
  })

  it('unlinks a resource', () => {
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.click(screen.getByRole('button', { name: 'Mock link book' }))
    expect(screen.getByText('Linked book: Dune')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Mock unlink' }))
    expect(screen.queryByText('Linked book: Dune')).not.toBeInTheDocument()
  })

  it('includes a resource with only a linked book (no text) in the submitted payload', async () => {
    mockCreateLearningPath.mockResolvedValue({ learningPath: { id: 'new-id' } })
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.click(screen.getByRole('button', { name: 'Mock link book' }))
    fireEvent.submit(screen.getByRole('button', { name: 'Save learning path' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateLearningPath).toHaveBeenCalledWith(
        expect.objectContaining({
          resources: [{ text: '', linkedBookId: 'b1', linkedFeedItemId: undefined }]
        })
      )
    })
  })

  it('links a book to an item and submits its id', async () => {
    const onSave = vi.fn()
    mockCreateLearningPath.mockResolvedValue({ learningPath: { id: 'new-id' } })
    render(<LearningPathForm onSave={onSave} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByPlaceholderText('Module title (e.g. Month 1)'), {
      target: { value: 'M1' }
    })
    fireEvent.change(screen.getByPlaceholderText('Description'), {
      target: { value: 'Read Dune' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Link book' }))
    fireEvent.click(screen.getByRole('button', { name: 'Mock pick item book' }))

    fireEvent.submit(screen.getByRole('button', { name: 'Save learning path' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateLearningPath).toHaveBeenCalledWith(
        expect.objectContaining({
          modules: [
            expect.objectContaining({
              items: [expect.objectContaining({ linkedBookId: 'b1' })]
            })
          ]
        })
      )
      expect(onSave).toHaveBeenCalledWith('new-id')
    })
  })

  it('unlinks a book from an item', () => {
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.click(screen.getByRole('button', { name: 'Link book' }))
    fireEvent.click(screen.getByRole('button', { name: 'Mock pick item book' }))
    expect(screen.getByText('📚 Dune')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Unlink' }))
    expect(screen.queryByText('📚 Dune')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Link book' })).toBeInTheDocument()
  })

  it('calls createLearningPath and onSave on submit, dropping empty rows', async () => {
    const onSave = vi.fn()
    mockCreateLearningPath.mockResolvedValue({ learningPath: { id: 'new-id' } })
    render(<LearningPathForm onSave={onSave} onCancel={vi.fn()} />)

    const titleInput = screen.getAllByRole('textbox')[0]
    fireEvent.change(titleInput, { target: { value: 'Learn Go' } })
    fireEvent.change(screen.getByPlaceholderText('Module title (e.g. Month 1)'), {
      target: { value: 'Month 1' }
    })
    fireEvent.change(screen.getByPlaceholderText('Description'), {
      target: { value: 'Read the tour of Go' }
    })
    fireEvent.submit(screen.getByRole('button', { name: 'Save learning path' }).closest('form')!)

    await waitFor(() => {
      expect(mockCreateLearningPath).toHaveBeenCalledWith(
        expect.objectContaining({
          title: 'Learn Go',
          modules: [
            expect.objectContaining({
              title: 'Month 1',
              items: [expect.objectContaining({ description: 'Read the tour of Go' })]
            })
          ],
          resources: []
        })
      )
      expect(onSave).toHaveBeenCalledWith('new-id')
    })
  })
})

describe('LearningPathForm (edit)', () => {
  const learningPath = create(LearningPathSchema, {
    id: 'lp-1',
    title: 'Existing Path',
    goal: 'Existing goal',
    routine: 'Daily',
    modules: [
      create(ModuleSchema, {
        title: 'M1',
        items: [create(ItemSchema, { type: 'read', description: 'item 1', completed: true })]
      })
    ],
    resources: [
      create(ResourceSchema, {
        text: 'A note',
        linkedBookId: 'b1',
        linkedBook: { title: 'Dune' }
      })
    ]
  })

  it('pre-fills fields from the given learning path', () => {
    render(<LearningPathForm learningPath={learningPath} onSave={vi.fn()} onCancel={vi.fn()} />)
    expect(screen.getByDisplayValue('Existing Path')).toBeInTheDocument()
    expect(screen.getByDisplayValue('Existing goal')).toBeInTheDocument()
    expect(screen.getByDisplayValue('Daily')).toBeInTheDocument()
    expect(screen.getByDisplayValue('M1')).toBeInTheDocument()
    expect(screen.getByDisplayValue('item 1')).toBeInTheDocument()
    expect(screen.getByDisplayValue('A note')).toBeInTheDocument()
    expect(screen.getByText('Linked book: Dune')).toBeInTheDocument()
  })

  it('pre-fills a book-linked item in edit mode', () => {
    const withBookItem = create(LearningPathSchema, {
      id: 'lp-1',
      title: 'Reading Path',
      modules: [
        create(ModuleSchema, {
          title: 'M1',
          items: [
            create(ItemSchema, {
              type: 'read',
              description: 'Read Dune',
              linkedBookId: 'b9',
              linkedBook: { title: 'Dune', progressPercent: 100 }
            })
          ]
        })
      ]
    })
    render(<LearningPathForm learningPath={withBookItem} onSave={vi.fn()} onCancel={vi.fn()} />)
    expect(screen.getByText('📚 Dune')).toBeInTheDocument()
  })

  it('calls updateLearningPath preserving the completed flag on submit', async () => {
    const onSave = vi.fn()
    mockUpdateLearningPath.mockResolvedValue({ learningPath: { id: 'lp-1' } })
    render(<LearningPathForm learningPath={learningPath} onSave={onSave} onCancel={vi.fn()} />)

    fireEvent.submit(screen.getByRole('button', { name: 'Save learning path' }).closest('form')!)

    await waitFor(() => {
      expect(mockUpdateLearningPath).toHaveBeenCalledWith(
        expect.objectContaining({
          id: 'lp-1',
          modules: [
            expect.objectContaining({
              items: [expect.objectContaining({ description: 'item 1', completed: true })]
            })
          ]
        })
      )
      expect(onSave).toHaveBeenCalledWith('lp-1')
    })
  })

  it('keeps quizzes and due strings the form does not edit', async () => {
    const quiz = [{ prompt: 'Q?', options: ['a', 'b'], correctAnswerIndex: 1 }]
    const withQuizAndDue = create(LearningPathSchema, {
      id: 'lp-1',
      title: 'Existing Path',
      modules: [
        create(ModuleSchema, {
          title: 'M1',
          quiz,
          items: [
            create(ItemSchema, {
              type: 'checkpoint',
              description: 'Pass the quiz',
              due: 'every sun at 18:00'
            })
          ]
        })
      ]
    })
    mockUpdateLearningPath.mockResolvedValue({ learningPath: { id: 'lp-1' } })
    render(<LearningPathForm learningPath={withQuizAndDue} onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.submit(screen.getByRole('button', { name: 'Save learning path' }).closest('form')!)

    await waitFor(() => {
      expect(mockUpdateLearningPath).toHaveBeenCalledWith(
        expect.objectContaining({
          modules: [
            expect.objectContaining({
              quiz: [expect.objectContaining({ prompt: 'Q?', correctAnswerIndex: 1 })],
              items: [expect.objectContaining({ due: 'every sun at 18:00' })]
            })
          ]
        })
      )
    })
  })

  it('edits one reminder schedule per item type and submits them', async () => {
    const withTypes = create(LearningPathSchema, {
      id: 'lp-1',
      title: 'Existing Path',
      reminderSchedules: { read: 'every day at 20:00' },
      modules: [
        create(ModuleSchema, {
          title: 'M1',
          items: [
            create(ItemSchema, { type: 'Read', description: 'a book' }),
            create(ItemSchema, { type: 'read', description: 'another book' }),
            create(ItemSchema, { type: 'checkpoint', description: 'quiz' })
          ]
        })
      ]
    })
    mockUpdateLearningPath.mockResolvedValue({ learningPath: { id: 'lp-1' } })
    render(<LearningPathForm learningPath={withTypes} onSave={vi.fn()} onCancel={vi.fn()} />)

    const reminders = within(screen.getByRole('group', { name: 'Todoist reminders' }))
    expect(reminders.getByLabelText('read')).toHaveValue('every day at 20:00')
    fireEvent.change(screen.getByLabelText('checkpoint'), {
      target: { value: 'every sun at 18:00' }
    })
    fireEvent.submit(screen.getByRole('button', { name: 'Save learning path' }).closest('form')!)

    await waitFor(() => {
      expect(mockUpdateLearningPath).toHaveBeenCalledWith(
        expect.objectContaining({
          reminderSchedules: { read: 'every day at 20:00', checkpoint: 'every sun at 18:00' }
        })
      )
    })
  })

  it('submits the goal and routine entered through their labelled fields', async () => {
    mockCreateLearningPath.mockResolvedValue({ learningPath: { id: 'new-id' } })
    render(<LearningPathForm onSave={vi.fn()} onCancel={vi.fn()} />)

    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Learn Go' } })
    fireEvent.change(screen.getByLabelText('Goal'), { target: { value: 'Ship it' } })
    fireEvent.change(screen.getByLabelText('Recurring routine'), { target: { value: 'Daily' } })
    fireEvent.submit(screen.getByRole('button', { name: 'Save learning path' }).closest('form')!)

    await waitFor(() =>
      expect(mockCreateLearningPath).toHaveBeenCalledWith(
        expect.objectContaining({ title: 'Learn Go', goal: 'Ship it', routine: 'Daily' })
      )
    )
  })
})
