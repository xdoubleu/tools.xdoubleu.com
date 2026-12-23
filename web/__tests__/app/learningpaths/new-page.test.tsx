import { render, screen, fireEvent } from '@testing-library/react'

const mockPush = vi.fn()

vi.mock('@/hooks/navigation', () => ({
  useRouter: () => ({ push: mockPush })
}))

type LearningPathFormProps = { onSave: (id: string) => void; onCancel: () => void }

vi.mock('@/components/learningpaths/LearningPathForm', () => ({
  __esModule: true,
  default: ({ onSave, onCancel }: LearningPathFormProps) => (
    <div data-testid="learning-path-form">
      <button onClick={() => onSave('new-id')}>save</button>
      <button onClick={onCancel}>cancel</button>
    </div>
  )
}))

import NewLearningPathPage from '@/app/learningpaths/new/page'

beforeEach(() => vi.clearAllMocks())

describe('NewLearningPathPage', () => {
  it('renders the heading and form', () => {
    render(<NewLearningPathPage />)
    expect(screen.getByRole('heading', { name: 'New learning path' })).toBeInTheDocument()
    expect(screen.getByTestId('learning-path-form')).toBeInTheDocument()
  })

  it('navigates to the new path on save', () => {
    render(<NewLearningPathPage />)
    fireEvent.click(screen.getByText('save'))
    expect(mockPush).toHaveBeenCalledWith('/learningpaths/new-id')
  })

  it('navigates back to the list on cancel', () => {
    render(<NewLearningPathPage />)
    fireEvent.click(screen.getByText('cancel'))
    expect(mockPush).toHaveBeenCalledWith('/learningpaths/list')
  })
})
