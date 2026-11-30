import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { Code, ConnectError } from '@connectrpc/connect'
import { usePathname } from '@/hooks/navigation'
import ReportProblemDialog from '@/components/report/ReportProblemDialog'
import { ReportKind } from '@/lib/gen/factory/v1/reports_pb'

const reportProblem = vi.fn()
vi.mock('@/lib/client', () => ({ createServiceClient: () => ({ reportProblem }) }))
vi.mock('@/lib/report/context', () => ({ reportContext: (route: string) => ({ route }) }))

function open(onClose = vi.fn()) {
  render(
    <MemoryRouter initialEntries={['/books']}>
      <ReportProblemDialog onClose={onClose} />
    </MemoryRouter>
  )
  return onClose
}

beforeEach(() => {
  reportProblem.mockReset()
  vi.mocked(usePathname).mockReturnValue('/books')
})

describe('ReportProblemDialog', () => {
  it('disables sending until there is text', () => {
    open()
    expect(screen.getByRole('button', { name: 'Send report' })).toBeDisabled()
    fireEvent.change(screen.getByLabelText('What happened?'), { target: { value: '  ' } })
    expect(screen.getByRole('button', { name: 'Send report' })).toBeDisabled()
  })

  it('sends a bug with its context and confirms with the task id', async () => {
    reportProblem.mockResolvedValue({ taskId: 'T-9' })
    const onClose = open()
    fireEvent.change(screen.getByLabelText('What happened?'), { target: { value: ' Broken ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))
    expect(await screen.findByText(/T-9/)).toBeInTheDocument()
    expect(reportProblem).toHaveBeenCalledWith({
      kind: ReportKind.BUG,
      text: 'Broken',
      context: { route: '/books' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(onClose).toHaveBeenCalled()
  })

  it('sends an idea when toggled', async () => {
    reportProblem.mockResolvedValue({ taskId: 'T-1' })
    open()
    fireEvent.click(screen.getByRole('tab', { name: 'Idea' }))
    fireEvent.change(screen.getByLabelText('What happened?'), { target: { value: 'More' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))
    await screen.findByText(/T-1/)
    expect(reportProblem.mock.calls[0][0].kind).toBe(ReportKind.IDEA)
  })

  it('shows the server message for invalid input', async () => {
    reportProblem.mockImplementation(() =>
      Promise.reject(new ConnectError('too long', Code.InvalidArgument))
    )
    open()
    fireEvent.change(screen.getByLabelText('What happened?'), { target: { value: 'x' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))
    expect(await screen.findByText('too long')).toBeInTheDocument()
  })

  it('shows a generic failure and keeps the text', async () => {
    reportProblem.mockImplementation(() => Promise.reject(new Error('boom')))
    open()
    fireEvent.change(screen.getByLabelText('What happened?'), { target: { value: 'x' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))
    expect(await screen.findByText("Couldn't send the report. Try again.")).toBeInTheDocument()
    await waitFor(() => expect(screen.getByLabelText('What happened?')).toHaveValue('x'))
  })

  it('cancels', () => {
    const onClose = open()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(onClose).toHaveBeenCalled()
  })
})
