import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { Code, ConnectError } from '@connectrpc/connect'
import RecoverCompletePage from '@/app/auth/recover/complete/page'

const mockGet = vi.fn()
const mockReplace = vi.fn()

vi.mock('@/hooks/navigation', () => ({
  useSearchParams: () => ({ get: mockGet }),
  useRouter: () => ({ replace: mockReplace })
}))

vi.mock('@/hooks/useAuth', () => ({
  passkeysSupported: vi.fn(),
  useRedeemPasskeyRecovery: vi.fn(),
  useRegisterPasskey: vi.fn()
}))

import { passkeysSupported, useRedeemPasskeyRecovery, useRegisterPasskey } from '@/hooks/useAuth'

const mockRedeemHook = vi.mocked(useRedeemPasskeyRecovery)
const mockRegisterHook = vi.mocked(useRegisterPasskey)
const mockSupported = vi.mocked(passkeysSupported)

beforeEach(() => {
  vi.clearAllMocks()
  mockGet.mockReturnValue('link-token')
  mockSupported.mockReturnValue(true)
})

describe('RecoverCompletePage', () => {
  it('is invalid without a token and never calls the api', () => {
    mockGet.mockReturnValue(null)
    const redeem = vi.fn()
    mockRedeemHook.mockReturnValue(redeem)
    mockRegisterHook.mockReturnValue(vi.fn())

    render(<RecoverCompletePage />)

    expect(screen.getByRole('alert')).toHaveTextContent('Invalid or expired recovery link.')
    expect(screen.getByRole('link', { name: 'Request a new link' })).toHaveAttribute(
      'href',
      '/auth/recover'
    )
    expect(redeem).not.toHaveBeenCalled()
  })

  it('opens the link once, then registers a passkey and goes home', async () => {
    const redeem = vi.fn().mockResolvedValue({})
    const register = vi.fn().mockResolvedValue({})
    mockRedeemHook.mockReturnValue(redeem)
    mockRegisterHook.mockReturnValue(register)

    render(<RecoverCompletePage />)

    fireEvent.change(await screen.findByLabelText('Passkey name'), {
      target: { value: ' My phone ' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Create passkey' }))

    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith('/'))
    expect(register).toHaveBeenCalledWith('My phone')
    expect(redeem).toHaveBeenCalledTimes(1)
    expect(redeem).toHaveBeenCalledWith('link-token')
  })

  it('shows the api message for a used or expired link', async () => {
    mockRedeemHook.mockReturnValue(
      vi.fn().mockRejectedValue(new ConnectError('invalid or expired', Code.Unauthenticated))
    )
    mockRegisterHook.mockReturnValue(vi.fn())

    render(<RecoverCompletePage />)

    expect(await screen.findByRole('alert')).toHaveTextContent('invalid or expired')
  })

  it('falls back to a generic message when the link fails oddly', async () => {
    mockRedeemHook.mockReturnValue(vi.fn().mockRejectedValue(new Error('x')))
    mockRegisterHook.mockReturnValue(vi.fn())

    render(<RecoverCompletePage />)

    expect(await screen.findByRole('alert')).toHaveTextContent('Invalid or expired recovery link.')
  })

  it.each([
    [new ConnectError('rejected', Code.InvalidArgument), 'rejected'],
    [new DOMException('no', 'NotAllowedError'), 'The passkey prompt was cancelled.'],
    [new Error('x'), 'Could not add the passkey.']
  ])('reports a failed registration (%#)', async (failure, message) => {
    mockRedeemHook.mockReturnValue(vi.fn().mockResolvedValue({}))
    mockRegisterHook.mockReturnValue(vi.fn().mockRejectedValue(failure))

    render(<RecoverCompletePage />)

    fireEvent.change(await screen.findByLabelText('Passkey name'), { target: { value: 'Key' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create passkey' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(message)
    expect(mockReplace).not.toHaveBeenCalled()
  })

  it('warns and blocks creation in a browser without passkey support', async () => {
    mockSupported.mockReturnValue(false)
    mockRedeemHook.mockReturnValue(vi.fn().mockResolvedValue({}))
    mockRegisterHook.mockReturnValue(vi.fn())

    render(<RecoverCompletePage />)

    expect(await screen.findByText(/can't create passkeys/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Create passkey' })).toBeDisabled()
  })
})
