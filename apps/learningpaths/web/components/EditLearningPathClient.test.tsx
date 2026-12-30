import { fireEvent, render, screen } from '@testing-library/react'

vi.mock('../hooks/useLearningPaths', () => ({
  useLearningPath: vi.fn()
}))

vi.mock('@/hooks/navigation', () => ({
  useRouter: vi.fn()
}))

type MockFormProps = {
  onSave: (id: string) => void
  onCancel: () => void
}

vi.mock('./LearningPathForm', () => {
  return {
    default: function MockLearningPathForm({ onSave, onCancel }: MockFormProps) {
      return (
        <div data-testid="learning-path-form">
          <button onClick={() => onSave('saved-id')}>Save path</button>
          <button onClick={onCancel}>Cancel edit</button>
        </div>
      )
    }
  }
})

import EditLearningPathClient from './EditLearningPathClient'
import { useLearningPath } from '../hooks/useLearningPaths'
import { useRouter } from '@/hooks/navigation'
import { create } from '@bufbuild/protobuf'
import {
  LearningPathSchema,
  GetLearningPathResponseSchema
} from '@/lib/gen/learningpaths/v1/learningpaths_pb'

const mockRouter = { push: vi.fn() }
const mockLearningPath = create(LearningPathSchema, { id: 'lp-1', title: 'Learn Go' })

beforeEach(() => {
  vi.clearAllMocks()
  // @ts-expect-error -- mock router returns partial AppRouterInstance
  vi.mocked(useRouter).mockReturnValue(mockRouter)
})

describe('EditLearningPathClient', () => {
  it('shows loading state when isLoading is true', () => {
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: undefined,
      isLoading: true,
      error: undefined
    })

    render(<EditLearningPathClient id="lp-1" />)
    expect(screen.getByText('Loading…')).toBeInTheDocument()
  })

  it('renders LearningPathForm when the path is loaded', () => {
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath: mockLearningPath }),
      isLoading: false,
      error: undefined
    })

    render(<EditLearningPathClient id="lp-1" />)
    expect(screen.getByTestId('learning-path-form')).toBeInTheDocument()
  })

  it('calls useLearningPath with the provided id', () => {
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: undefined,
      isLoading: false,
      error: undefined
    })

    render(<EditLearningPathClient id="lp-123" />)
    expect(useLearningPath).toHaveBeenCalledWith('lp-123')
  })

  it('renders back link with correct href', () => {
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath: mockLearningPath }),
      isLoading: false,
      error: undefined
    })

    render(<EditLearningPathClient id="lp-1" />)
    const backLink = screen.getByRole('link', { name: 'Learn Go' })
    expect(backLink).toHaveAttribute('href', '/lp-1')
  })

  it('goes to the saved path and back to the path', () => {
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: create(GetLearningPathResponseSchema, { learningPath: mockLearningPath }),
      isLoading: false,
      error: undefined
    })

    render(<EditLearningPathClient id="lp-1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Save path' }))
    expect(mockRouter.push).toHaveBeenCalledWith('/saved-id')
    fireEvent.click(screen.getByRole('button', { name: 'Cancel edit' }))
    expect(mockRouter.push).toHaveBeenCalledWith('/lp-1')
  })

  it('renders page title', () => {
    // @ts-expect-error -- mock returns partial SWRResponse for test purposes
    vi.mocked(useLearningPath).mockReturnValue({
      data: undefined,
      isLoading: false,
      error: undefined
    })

    render(<EditLearningPathClient id="lp-1" />)
    expect(screen.getByText('Edit learning path')).toBeInTheDocument()
  })
})
