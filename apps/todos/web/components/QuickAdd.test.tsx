import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QuickAdd } from './QuickAdd'

const parsed = {
  title: 'Pay rent',
  project: 'home',
  labels: ['bills'],
  priority: 4,
  dueDate: '2030-01-05'
}
const fetchMock = vi.fn()

beforeEach(() => {
  fetchMock.mockReset().mockResolvedValue(Response.json(parsed))
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => vi.unstubAllGlobals())

describe('QuickAdd', () => {
  it('is a plain form with a hidden intent, and previews while typing', async () => {
    const { container } = render(<QuickAdd />)
    const form = container.querySelector('form')!
    expect(form).toHaveAttribute('method', 'post')
    expect(form.querySelector('input[name="intent"]')).toHaveValue('quick-add')
    expect(screen.getByRole('button', { name: 'Add' })).toHaveAttribute('type', 'submit')
    expect(fetchMock).not.toHaveBeenCalled()

    const input = screen.getByLabelText('Add a task')
    fireEvent.change(input, { target: { value: 'Pay rent #home @bills p1' } })
    expect(screen.getAllByText('#home').length).toBeGreaterThan(0)

    expect(await screen.findByText('Due 05/01/2030')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Pay rent')
    expect(screen.getByText('P1')).toBeInTheDocument()
    expect(screen.getAllByText('@bills').length).toBeGreaterThan(0)
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/quick-add/preview?line=Pay+rent+%23home+%40bills+p1'),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
  })

  it('clears the preview when the line is cleared, and survives a refused preview', async () => {
    render(<QuickAdd />)
    const input = screen.getByLabelText('Add a task')
    fireEvent.change(input, { target: { value: 'Pay rent #home' } })
    expect(await screen.findByRole('status')).toHaveTextContent('Pay rent')
    fireEvent.change(input, { target: { value: '  ' } })
    await waitFor(() => expect(screen.queryByRole('status')).not.toBeInTheDocument())

    fetchMock.mockRejectedValueOnce(new Error('no'))
    fireEvent.change(input, { target: { value: 'x' } })
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
  })

  it('shows a refused line and its error', () => {
    render(<QuickAdd line="Bad line" error="Write what needs doing." />)
    expect(screen.getByLabelText('Add a task')).toHaveValue('Bad line')
    expect(screen.getByRole('alert')).toHaveTextContent('Write what needs doing.')
  })
})
