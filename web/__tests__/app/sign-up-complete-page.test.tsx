import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { ConnectError } from '@connectrpc/connect'
import SignUpCompletePage from '@/app/auth/sign-up/complete/page'

const mockGet = vi.fn()
const mockReplace = vi.fn()

vi.mock('@/hooks/navigation', () => ({
  useSearchParams: () => ({ get: mockGet }),
  useRouter: () => ({ replace: mockReplace })
}))

vi.mock('@/hooks/useAuth', () => ({
  passkeysSupported: vi.fn(),
  useRedeemSignUp: vi.fn(),
  useSignUp: vi.fn()
}))

import { passkeysSupported, useRedeemSignUp, useSignUp } from '@/hooks/useAuth'

const mockRedeemHook = vi.mocked(useRedeemSignUp)
const mockSignUpHook = vi.mocked(useSignUp)
const mockSupported = vi.mocked(passkeysSupported)

beforeEach(() => {
  vi.clearAllMocks()
  mockGet.mockReturnValue('link-token')
  mockSupported.mockReturnValue(true)
})

describe('SignUpCompletePage', () => {
  it('is invalid without a token and never calls the api', () => {
    mockGet.mockReturnValue(null)
    const redeem = vi.fn()
    mockRedeemHook.mockReturnValue(redeem)
    mockSignUpHook.mockReturnValue(vi.fn())

    render(<SignUpCompletePage />)

    expect(screen.getByRole('alert')).toHaveTextContent('Invalid or expired sign-up link.')
    expect(screen.getByRole('link', { name: 'Request a new link' })).toHaveAttribute(
      'href',
      '/auth/sign-up'
    )
    expect(redeem).not.toHaveBeenCalled()
  })

  it('opens the link once, then creates the passkey and goes home', async () => {
    const redeem = vi.fn().mockResolvedValue('a@b.c')
    const signUp = vi.fn().mockResolvedValue(undefined)
    mockRedeemHook.mockReturnValue(redeem)
    mockSignUpHook.mockReturnValue(signUp)

    render(<SignUpCompletePage />)

    expect(await screen.findByText(/a@b.c is verified/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Create passkey' }))

    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith('/'))
    expect(redeem).toHaveBeenCalledTimes(1)
    expect(redeem).toHaveBeenCalledWith('link-token')
  })

  it('shows the server message for a rejected link', async () => {
    mockRedeemHook.mockReturnValue(vi.fn().mockRejectedValue(new ConnectError('link expired')))
    mockSignUpHook.mockReturnValue(vi.fn())

    render(<SignUpCompletePage />)

    expect(await screen.findByRole('alert')).toHaveTextContent('link expired')
  })

  it('falls back to a generic message for a rejected link', async () => {
    mockRedeemHook.mockReturnValue(vi.fn().mockRejectedValue(new Error('net')))
    mockSignUpHook.mockReturnValue(vi.fn())

    render(<SignUpCompletePage />)

    expect(await screen.findByRole('alert')).toHaveTextContent('Invalid or expired sign-up link.')
  })

  it.each([
    ['a server refusal', new ConnectError('nope'), 'nope'],
    [
      'a cancelled prompt',
      new DOMException('x', 'NotAllowedError'),
      'The passkey prompt was cancelled.'
    ],
    ['another failure', new Error('boom'), 'Could not create the passkey.']
  ])('reports %s', async (_n, err, message) => {
    mockRedeemHook.mockReturnValue(vi.fn().mockResolvedValue('a@b.c'))
    mockSignUpHook.mockReturnValue(vi.fn().mockRejectedValue(err))

    render(<SignUpCompletePage />)
    fireEvent.click(await screen.findByRole('button', { name: 'Create passkey' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(message)
    expect(mockReplace).not.toHaveBeenCalled()
  })

  it('warns and blocks when the browser cannot create passkeys', async () => {
    mockSupported.mockReturnValue(false)
    mockRedeemHook.mockReturnValue(vi.fn().mockResolvedValue('a@b.c'))
    mockSignUpHook.mockReturnValue(vi.fn())

    render(<SignUpCompletePage />)

    expect(await screen.findByRole('alert')).toHaveTextContent("can't create passkeys")
    expect(screen.getByRole('button', { name: 'Create passkey' })).toBeDisabled()
  })
})
