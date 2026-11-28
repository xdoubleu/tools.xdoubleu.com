import { render, screen, fireEvent } from '@testing-library/react'
import { Code, ConnectError } from '@connectrpc/connect'
import RecoverPage from '@/app/auth/recover/page'

vi.mock('@/hooks/useAuth', () => ({
  useRequestPasskeyRecovery: vi.fn()
}))

import { useRequestPasskeyRecovery } from '@/hooks/useAuth'

const mockUseRequest = vi.mocked(useRequestPasskeyRecovery)

function submit(email = 'a@example.com') {
  fireEvent.change(screen.getByLabelText('Email'), { target: { value: email } })
  fireEvent.click(screen.getByRole('button', { name: 'Send recovery link' }))
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('RecoverPage', () => {
  it('renders the heading, an email field and a way back', () => {
    mockUseRequest.mockReturnValue(vi.fn())

    render(<RecoverPage />)

    expect(screen.getByRole('heading', { level: 1, name: "Can't sign in?" })).toBeInTheDocument()
    expect(screen.getByLabelText('Email')).toHaveAttribute('autocomplete', 'email')
    expect(screen.getByRole('link', { name: 'Back to sign in' })).toHaveAttribute(
      'href',
      '/auth/sign-in'
    )
  })

  it('answers the same way whether or not the account exists', async () => {
    const request = vi.fn().mockResolvedValue({})
    mockUseRequest.mockReturnValue(request)

    render(<RecoverPage />)
    submit()

    expect(
      await screen.findByText(/If an account with that email exists, we sent a link/)
    ).toBeInTheDocument()
    expect(request).toHaveBeenCalledWith('a@example.com')
  })

  it('shows the api message when rate limited', async () => {
    mockUseRequest.mockReturnValue(
      vi.fn().mockRejectedValue(new ConnectError('too many attempts', Code.ResourceExhausted))
    )

    render(<RecoverPage />)
    submit()

    expect(await screen.findByRole('alert')).toHaveTextContent('too many attempts')
  })

  it('shows a generic message on other errors', async () => {
    mockUseRequest.mockReturnValue(vi.fn().mockRejectedValue(new Error('x')))

    render(<RecoverPage />)
    submit()

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Something went wrong. Please try again.'
    )
  })
})
