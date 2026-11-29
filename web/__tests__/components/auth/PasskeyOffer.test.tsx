import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { PasskeyOffer } from '@/components/auth/PasskeyOffer'

const mockRegister = vi.fn()
const mockDismiss = vi.fn()

vi.mock('@/hooks/useAuth', () => ({
  useRegisterPasskey: () => mockRegister,
  useDismissPasskeyOffer: () => mockDismiss
}))

const onDone = vi.fn()

beforeEach(() => {
  vi.clearAllMocks()
  mockRegister.mockResolvedValue(undefined)
  mockDismiss.mockResolvedValue(undefined)
})

describe('PasskeyOffer', () => {
  it('creates a passkey, then continues', async () => {
    render(<PasskeyOffer onDone={onDone} />)
    expect(screen.getByText('Sign in faster with a passkey')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Create passkey' }))

    await waitFor(() => expect(onDone).toHaveBeenCalled())
    expect(mockRegister).toHaveBeenCalledWith(expect.stringMatching(/^Passkey \d{4}-\d{2}-\d{2}$/))
    expect(mockDismiss).not.toHaveBeenCalled()
  })

  it('stays on the page when the passkey prompt is cancelled', async () => {
    mockRegister.mockRejectedValue(new DOMException('no', 'NotAllowedError'))
    render(<PasskeyOffer onDone={onDone} />)

    fireEvent.click(screen.getByRole('button', { name: 'Create passkey' }))

    expect(await screen.findByText('The passkey prompt was cancelled.')).toBeInTheDocument()
    expect(onDone).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: 'Not now' })).toBeEnabled()
  })

  it('says so when creating fails for another reason', async () => {
    mockRegister.mockRejectedValue(new Error('boom'))
    render(<PasskeyOffer onDone={onDone} />)

    fireEvent.click(screen.getByRole('button', { name: 'Create passkey' }))

    expect(await screen.findByText(/Could not create the passkey/)).toBeInTheDocument()
    expect(onDone).not.toHaveBeenCalled()
  })

  it('records "Not now" and continues, even when recording fails', async () => {
    const { unmount } = render(<PasskeyOffer onDone={onDone} />)
    fireEvent.click(screen.getByRole('button', { name: 'Not now' }))
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1))
    expect(mockDismiss).toHaveBeenCalled()
    unmount()

    mockDismiss.mockRejectedValue(new Error('offline'))
    render(<PasskeyOffer onDone={onDone} />)
    fireEvent.click(screen.getByRole('button', { name: 'Not now' }))
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(2))
  })
})
