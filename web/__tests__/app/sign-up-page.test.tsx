import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { ConnectError } from '@connectrpc/connect'
import SignUpPage from '@/app/auth/sign-up/page'

vi.mock('@/hooks/useAuth', () => ({ useRequestSignUp: vi.fn() }))

import { useRequestSignUp } from '@/hooks/useAuth'

const mockHook = vi.mocked(useRequestSignUp)

beforeEach(() => vi.clearAllMocks())

describe('SignUpPage', () => {
  it('asks for an email only, no password', () => {
    mockHook.mockReturnValue(vi.fn())
    render(<SignUpPage />)
    expect(screen.getByLabelText('Email')).toBeInTheDocument()
    expect(screen.queryByLabelText('Password')).not.toBeInTheDocument()
  })

  it('requests the link and confirms', async () => {
    const request = vi.fn().mockResolvedValue({})
    mockHook.mockReturnValue(request)
    render(<SignUpPage />)

    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'a@b.c' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send verification link' }))

    expect(await screen.findByText(/Check your email/)).toBeInTheDocument()
    expect(request).toHaveBeenCalledWith('a@b.c')
  })

  it('shows a server refusal', async () => {
    mockHook.mockReturnValue(vi.fn().mockRejectedValue(new ConnectError('bad email')))
    render(<SignUpPage />)

    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'a@b.c' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send verification link' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('bad email')
  })

  it('shows a generic message for other errors', async () => {
    mockHook.mockReturnValue(vi.fn().mockRejectedValue(new Error('net')))
    render(<SignUpPage />)

    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'a@b.c' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send verification link' }))

    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong'))
  })
})
