import { render, screen, fireEvent, waitFor, within } from '@testing-library/react'

const mockMutate = vi.fn(async () => undefined)
const mockDeleteLearningPath = vi.fn()
const mockRecordItemProgress = vi.fn()
const mockSetLearningPathPaused = vi.fn()

vi.mock('@/hooks/useLearningPaths', () => ({
  useLearningPath: vi.fn(),
  useDeleteLearningPath: () => mockDeleteLearningPath,
  useRecordItemProgress: () => mockRecordItemProgress,
  useSetLearningPathPaused: () => mockSetLearningPathPaused
}))

vi.mock('@/hooks/navigation', () => ({
  useRouter: vi.fn()
}))

vi.mock('@/hooks/useTodoistConnection', () => ({
  useTodoistConnection: vi.fn(() => ({ data: undefined }))
}))

import PathClient from '@/app/learningpaths/[id]/PathClient'
import { useLearningPath } from '@/hooks/useLearningPaths'
import { useRouter } from '@/hooks/navigation'
import { useTodoistConnection } from '@/hooks/useTodoistConnection'
import { create } from '@bufbuild/protobuf'
import {
  LearningPathSchema,
  ModuleSchema,
  ItemSchema,
  ResourceSchema,
  QuizQuestionSchema,
  GetLearningPathResponseSchema
} from '@/lib/gen/learningpaths/v1/learningpaths_pb'

const mockRouter = { push: vi.fn() }

beforeEach(() => {
  vi.clearAllMocks()
  // @ts-expect-error -- partial mock
  vi.mocked(useRouter).mockReturnValue(mockRouter)
})

function openDelete() {
  fireEvent.click(screen.getByRole('button', { name: 'More actions' }))
  fireEvent.click(screen.getByRole('menuitem', { name: 'Delete' }))
}

type RenderWithTodoistStatus = { connected: boolean; needsReconnect: boolean }

describe('PathClient', () => {
  it('shows loading state', () => {
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: undefined,
      isLoading: true,
      error: undefined,
      mutate: mockMutate
    })
    render(<PathClient id="lp1" />)
    expect(screen.getByText('Loading learning path…')).toBeInTheDocument()
    const crumbs = screen.getByRole('navigation', { name: 'Breadcrumb' })
    expect(within(crumbs).getByRole('link', { name: 'Learning paths' })).toHaveAttribute(
      'href',
      '/learningpaths/list'
    )
    expect(within(crumbs).getByText('Learning path')).toBeInTheDocument()
  })

  it('shows error state', () => {
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('fail'),
      mutate: mockMutate
    })
    render(<PathClient id="lp1" />)
    expect(screen.getByText('Failed to load learning path.')).toBeInTheDocument()
  })

  it('renders modules, items, resources and progress count', () => {
    const learningPath = create(LearningPathSchema, {
      id: 'lp1',
      title: 'Learn Go',
      goal: 'Ship it',
      routine: 'Daily',
      modules: [
        create(ModuleSchema, {
          id: 'm1',
          title: 'Month 1',
          items: [
            create(ItemSchema, { id: 'i1', type: 'read', description: 'Read', completed: true }),
            create(ItemSchema, { id: 'i2', description: 'Write', completed: false })
          ]
        })
      ],
      resources: [create(ResourceSchema, { id: 'r1', text: 'https://go.dev' })]
    })
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath }),
      isLoading: false,
      error: undefined,
      mutate: mockMutate
    })
    render(<PathClient id="lp1" />)
    expect(screen.getByRole('heading', { name: 'Learn Go' })).toBeInTheDocument()
    expect(screen.getByText('Ship it')).toBeInTheDocument()
    expect(screen.getByText('Routine: Daily')).toBeInTheDocument()
    expect(screen.getByText('1/2 items complete')).toBeInTheDocument()
    expect(screen.getByText('Read')).toBeInTheDocument()
    expect(screen.getByText('Write')).toBeInTheDocument()
    expect(screen.getByText('https://go.dev')).toBeInTheDocument()
    const checkboxes = screen.getAllByRole('checkbox')
    expect(checkboxes[0]).toBeChecked()
    expect(checkboxes[1]).not.toBeChecked()
  })

  it('links each open module quiz to its own page and marks passed ones', () => {
    const quiz = [create(QuizQuestionSchema, { prompt: 'Q', options: ['a', 'b'] })]
    const learningPath = create(LearningPathSchema, {
      id: 'lp1',
      title: 'Learn Go',
      modules: [
        create(ModuleSchema, {
          id: 'm1',
          title: 'Week 1',
          items: [create(ItemSchema, { id: 'c1', type: 'checkpoint', description: 'Quiz 1' })],
          quiz
        }),
        create(ModuleSchema, {
          id: 'm2',
          title: 'Week 2',
          items: [
            create(ItemSchema, {
              id: 'c2',
              type: 'checkpoint',
              description: 'Quiz 2',
              completed: true
            })
          ],
          quiz
        }),
        create(ModuleSchema, {
          id: 'm3',
          title: 'Week 3',
          items: [create(ItemSchema, { id: 'i3', description: 'No quiz here' })]
        })
      ]
    })
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath }),
      isLoading: false,
      error: undefined,
      mutate: mockMutate
    })
    render(<PathClient id="lp1" />)

    const links = screen.getAllByRole('link', { name: 'Take quiz (1 questions)' })
    expect(links).toHaveLength(1)
    expect(links[0]).toHaveAttribute('href', '/learningpaths/lp1/quiz/m1')
    expect(screen.getByText('Quiz passed')).toBeInTheDocument()
  })

  it('renders linked book/feed item resources and orphaned link fallbacks', () => {
    const learningPath = create(LearningPathSchema, {
      id: 'lp1',
      title: 'Learn Go',
      resources: [
        create(ResourceSchema, {
          id: 'r-book-progress',
          linkedBookId: 'b1',
          linkedBook: { title: 'Dune', status: 'in_progress', progressPercent: 42 }
        }),
        create(ResourceSchema, {
          id: 'r-book-no-progress',
          linkedBookId: 'b2',
          linkedBook: { title: 'Foundation', status: 'to_read', progressPercent: 0 }
        }),
        create(ResourceSchema, {
          id: 'r-feed-read',
          linkedFeedItemId: 'f1',
          linkedFeedItem: { title: 'Read Article', read: true }
        }),
        create(ResourceSchema, {
          id: 'r-feed-unread',
          linkedFeedItemId: 'f2',
          linkedFeedItem: { title: 'Unread Article', read: false }
        }),
        create(ResourceSchema, {
          id: 'r-orphan-book',
          linkedBookId: 'b3'
        }),
        create(ResourceSchema, {
          id: 'r-orphan-feed',
          linkedFeedItemId: 'f3'
        })
      ]
    })
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath }),
      isLoading: false,
      error: undefined,
      mutate: mockMutate
    })
    render(<PathClient id="lp1" />)

    expect(screen.getByText(/Dune/)).toBeInTheDocument()
    expect(screen.getByText(/, 42%/)).toBeInTheDocument()
    expect(screen.getByText(/Foundation/)).toBeInTheDocument()
    expect(screen.getByText(/— to read/)).toBeInTheDocument()
    expect(screen.getByText(/Read Article/)).toBeInTheDocument()
    expect(screen.getByText(/— read/)).toBeInTheDocument()
    expect(screen.getByText(/Unread Article/)).toBeInTheDocument()
    expect(screen.getByText(/— unread/)).toBeInTheDocument()
    expect(screen.getAllByText('Linked resource no longer available')).toHaveLength(2)
  })

  it('hides the manual toggle for book-linked items and shows book progress', () => {
    const learningPath = create(LearningPathSchema, {
      id: 'lp1',
      title: 'Learn Go',
      modules: [
        create(ModuleSchema, {
          id: 'm1',
          title: 'Month 1',
          items: [
            create(ItemSchema, {
              id: 'i1',
              type: 'read',
              description: 'Read Dune',
              linkedBookId: 'b1',
              linkedBook: { title: 'Dune', status: 'in_progress', progressPercent: 42 }
            }),
            create(ItemSchema, { id: 'i2', description: 'Write summary', completed: false })
          ]
        })
      ]
    })
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath }),
      isLoading: false,
      error: undefined,
      mutate: mockMutate
    })
    render(<PathClient id="lp1" />)

    // The book-linked item shows its book + progress and NO manual checkbox.
    expect(screen.getByText(/Read Dune/)).toBeInTheDocument()
    expect(screen.getAllByText(/Dune/).length).toBeGreaterThan(0)
    expect(screen.getByText(/, 42%/)).toBeInTheDocument()
    // Only the plain "do" item renders a checkbox.
    const checkboxes = screen.getAllByRole('checkbox')
    expect(checkboxes).toHaveLength(1)
    expect(screen.getByText('Write summary')).toBeInTheDocument()
  })

  it('records progress and revalidates when a checkbox is toggled', async () => {
    const learningPath = create(LearningPathSchema, {
      id: 'lp1',
      title: 'Learn Go',
      modules: [
        create(ModuleSchema, {
          id: 'm1',
          title: 'Month 1',
          items: [create(ItemSchema, { id: 'i1', description: 'Read', completed: false })]
        })
      ]
    })
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath }),
      isLoading: false,
      error: undefined,
      mutate: mockMutate
    })
    render(<PathClient id="lp1" />)

    fireEvent.click(screen.getByRole('checkbox'))

    await waitFor(() => {
      expect(mockRecordItemProgress).toHaveBeenCalledWith({ itemId: 'i1', completed: true })
      expect(mockMutate).toHaveBeenCalled()
    })
  })

  it('trails the breadcrumb to the list and marks Delete destructive', () => {
    const learningPath = create(LearningPathSchema, { id: 'lp1', title: 'Learn Go' })
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath }),
      isLoading: false,
      error: undefined,
      mutate: mockMutate
    })
    render(<PathClient id="lp1" />)
    const crumbs = screen.getByRole('navigation', { name: 'Breadcrumb' })
    expect(within(crumbs).getByRole('link', { name: 'Learning paths' })).toHaveAttribute(
      'href',
      '/learningpaths/list'
    )
    expect(within(crumbs).getByText('Learn Go')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'More actions' }))
    expect(screen.getByRole('menuitem', { name: 'Delete' })).toHaveClass('text-danger')
  })

  it('deletes the learning path after confirming and navigates back to the list', async () => {
    const learningPath = create(LearningPathSchema, { id: 'lp1', title: 'Learn Go' })
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath }),
      isLoading: false,
      error: undefined,
      mutate: mockMutate
    })
    mockDeleteLearningPath.mockResolvedValue({})
    render(<PathClient id="lp1" />)

    openDelete()
    const dialog = screen.getByRole('dialog', { name: 'Delete Learn Go?' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))

    await waitFor(() => {
      expect(mockDeleteLearningPath).toHaveBeenCalledWith({ id: 'lp1' })
      expect(mockRouter.push).toHaveBeenCalledWith('/learningpaths/list')
    })
  })

  it('cancels the delete confirmation', () => {
    const learningPath = create(LearningPathSchema, { id: 'lp1', title: 'Learn Go' })
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath }),
      isLoading: false,
      error: undefined,
      mutate: mockMutate
    })
    render(<PathClient id="lp1" />)

    openDelete()
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(mockDeleteLearningPath).not.toHaveBeenCalled()
  })

  describe('Todoist reminders', () => {
    function renderWithTodoist(status: RenderWithTodoistStatus, paused = false) {
      // @ts-expect-error -- partial SWRResponse
      vi.mocked(useTodoistConnection).mockReturnValue({ data: status })
      // @ts-expect-error -- partial SWRResponse
      vi.mocked(useLearningPath).mockReturnValue({
        data: create(GetLearningPathResponseSchema, {
          learningPath: create(LearningPathSchema, { id: 'lp1', title: 'Learn Go', paused })
        }),
        isLoading: false,
        error: undefined,
        mutate: mockMutate
      })
      render(<PathClient id="lp1" />)
    }

    it('says reminders are automatic when connected', () => {
      renderWithTodoist({ connected: true, needsReconnect: false })
      expect(
        screen.getByText(/next step appears in your “Learning paths” Todoist project/)
      ).toBeInTheDocument()
      expect(screen.queryByRole('link', { name: /Todoist/ })).not.toBeInTheDocument()
    })

    it('says a paused path has no reminders', () => {
      renderWithTodoist({ connected: true, needsReconnect: false }, true)
      expect(screen.getByText(/This path is paused/)).toBeInTheDocument()
      expect(screen.queryByText(/created automatically/)).not.toBeInTheDocument()
    })

    it('pauses the path and revalidates', async () => {
      mockSetLearningPathPaused.mockResolvedValue({})
      renderWithTodoist({ connected: true, needsReconnect: false })

      fireEvent.click(screen.getByRole('button', { name: 'Pause' }))

      await waitFor(() => {
        expect(mockSetLearningPathPaused).toHaveBeenCalledWith({ id: 'lp1', paused: true })
        expect(mockMutate).toHaveBeenCalled()
      })
    })

    it('resumes a paused path', async () => {
      mockSetLearningPathPaused.mockResolvedValue({})
      renderWithTodoist({ connected: false, needsReconnect: false }, true)

      fireEvent.click(screen.getByRole('button', { name: 'Resume' }))

      await waitFor(() => {
        expect(mockSetLearningPathPaused).toHaveBeenCalledWith({ id: 'lp1', paused: false })
        expect(screen.getByRole('button', { name: 'Resume' })).toBeEnabled()
      })
    })

    it('asks to reconnect when the connection lacks scopes', () => {
      renderWithTodoist({ connected: true, needsReconnect: true })
      expect(screen.getByText(/paused until you reconnect/)).toBeInTheDocument()
      expect(screen.getByRole('link', { name: 'Reconnect Todoist' })).toHaveAttribute(
        'href',
        '/learningpaths/settings'
      )
    })
  })
})
