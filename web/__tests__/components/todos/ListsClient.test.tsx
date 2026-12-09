import { fireEvent, render, screen } from '@testing-library/react'

const actions = vi.hoisted(() => ({
  createProject: vi.fn().mockResolvedValue(undefined),
  updateProject: vi.fn().mockResolvedValue(undefined),
  deleteProject: vi.fn().mockResolvedValue(undefined),
  createLabel: vi.fn().mockResolvedValue(undefined),
  updateLabel: vi.fn().mockResolvedValue(undefined),
  deleteLabel: vi.fn().mockResolvedValue(undefined)
}))
const state = vi.hoisted(() => ({
  projects: { data: { projects: [{ id: 'p1', name: 'Home', color: 'red' }] } } as {
    data?: unknown
    error?: unknown
  },
  labels: { data: { labels: [] } } as { data?: unknown; error?: unknown }
}))
vi.mock('@/hooks/useTodos', () => ({
  useProjects: () => state.projects,
  useLabels: () => state.labels,
  useTodoActions: () => actions
}))
vi.mock('@/components/AppSections', () => ({ default: () => <i /> }))

import ListsClient from '@/components/todos/ListsClient'

describe('ListsClient', () => {
  beforeEach(() => vi.clearAllMocks())

  it('creates, renames and deletes a project', async () => {
    render(<ListsClient />)
    expect(screen.getByText('No labels yet.')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('New project'), { target: { value: 'Work' } })
    fireEvent.click(screen.getAllByRole('button', { name: 'Add' })[0])
    await vi.waitFor(() => expect(actions.createProject).toHaveBeenCalledWith('Work', ''))

    fireEvent.click(screen.getByRole('button', { name: 'Rename' }))
    fireEvent.change(screen.getByLabelText('Rename Home'), { target: { value: 'House' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await vi.waitFor(() => expect(actions.updateProject).toHaveBeenCalledWith('p1', 'House', 'red'))

    fireEvent.click(await screen.findByRole('button', { name: 'Delete' }))
    const buttons = await screen.findAllByRole('button', { name: 'Delete' })
    fireEvent.click(buttons[buttons.length - 1])
    await vi.waitFor(() => expect(actions.deleteProject).toHaveBeenCalledWith('p1'))
  })

  it('shows a failure and loading/error states', async () => {
    actions.createLabel.mockRejectedValueOnce(new Error('no'))
    state.projects = { error: new Error('x') }
    state.labels = {}
    render(<ListsClient />)
    expect(screen.getByText('Failed to load projects.')).toBeInTheDocument()
    expect(screen.getByText('Loading labels…')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('New label'), { target: { value: 'x' } })
    fireEvent.click(screen.getAllByRole('button', { name: 'Add' })[1])
    expect(await screen.findByText('Could not save the label.')).toBeInTheDocument()
  })

  it('opens the shortcuts sheet with ?', () => {
    render(<ListsClient />)
    fireEvent.keyDown(document.body, { key: '?' })
    expect(screen.getByText('Keyboard shortcuts')).toBeInTheDocument()
  })

  it('ignores task keys', () => {
    render(<ListsClient />)
    fireEvent.keyDown(document.body, { key: 'q' })
    expect(screen.queryByText('Keyboard shortcuts')).toBeNull()
  })
})
