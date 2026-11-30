import { Code, ConnectError } from '@connectrpc/connect'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { PasswordSection } from '@/components/settings/PasswordSection'

const mockReload = vi.fn()
const mockRemovePassword = vi.fn()
const mockUpdatePassword = vi.fn()
const mockSignOut = vi.fn()
const mockReplace = vi.fn()
const mockMutate = vi.fn()

vi.mock('swr', () => ({ mutate: (...args: unknown[]) => mockMutate(...args) }))
vi.mock('@/hooks/navigation', () => ({ useRouter: () => ({ replace: mockReplace }) }))
vi.mock('@/hooks/useAuth', () => ({
  usePasskeys: vi.fn(),
  useRemovePassword: () => mockRemovePassword,
  useUpdatePassword: () => mockUpdatePassword,
  useSignOut: () => mockSignOut
}))

import { usePasskeys } from '@/hooks/useAuth'

function state(hasPassword: boolean, passkeys: unknown[] = [{ id: 'p1' }]) {
  // @ts-expect-error -- mock returns partial hook response for test purposes
  vi.mocked(usePasskeys).mockReturnValue({ data: { passkeys, hasPassword }, mutate: mockReload })
}

beforeEach(() => {
  vi.clearAllMocks()
  mockReload.mockResolvedValue(undefined)
  mockRemovePassword.mockResolvedValue(undefined)
  mockUpdatePassword.mockResolvedValue(undefined)
  state(true)
})

describe('PasswordSection', () => {
  it('shows nothing while loading, or without a passkey to fall back on', () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    vi.mocked(usePasskeys).mockReturnValue({ data: undefined, mutate: mockReload })
    const { container, unmount } = render(<PasswordSection />)
    expect(container).toBeEmptyDOMElement()
    unmount()

    state(true, [])
    const second = render(<PasswordSection />)
    expect(second.container).toBeEmptyDOMElement()
  })

  it('removes the password only after confirming, then refreshes', async () => {
    render(<PasswordSection />)
    fireEvent.click(screen.getByRole('button', { name: 'Remove password' }))
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cancel' }))
    expect(mockRemovePassword).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: 'Remove password' }))
    fireEvent.click(
      within(screen.getByRole('dialog')).getByRole('button', { name: 'Remove password' })
    )
    await waitFor(() => expect(mockRemovePassword).toHaveBeenCalled())
    await waitFor(() => expect(mockReload).toHaveBeenCalled())
    expect(mockMutate).toHaveBeenCalledWith('/auth/current-user')
  })

  it('asks to sign in again when the sign-in is too old', async () => {
    mockRemovePassword.mockRejectedValue(new ConnectError('stale', Code.FailedPrecondition))
    mockSignOut.mockResolvedValue(undefined)
    render(<PasswordSection />)
    fireEvent.click(screen.getByRole('button', { name: 'Remove password' }))
    fireEvent.click(
      within(screen.getByRole('dialog')).getByRole('button', { name: 'Remove password' })
    )

    fireEvent.click(await screen.findByRole('button', { name: 'Sign in again' }))
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith('/auth/sign-in?next=%2Fsettings'))
    expect(mockSignOut).toHaveBeenCalled()
  })

  it('shows the server message, or a generic failure', async () => {
    mockRemovePassword.mockRejectedValueOnce(new ConnectError('no passkey', Code.InvalidArgument))
    render(<PasswordSection />)
    const remove = () => {
      fireEvent.click(screen.getByRole('button', { name: 'Remove password' }))
      fireEvent.click(
        within(screen.getByRole('dialog')).getByRole('button', { name: 'Remove password' })
      )
    }
    remove()
    expect(await screen.findByText('no passkey')).toBeInTheDocument()

    mockRemovePassword.mockRejectedValueOnce(new Error('boom'))
    remove()
    expect(await screen.findByText('Could not remove the password.')).toBeInTheDocument()
  })

  it('sets a password on a passwordless account', async () => {
    state(false)
    render(<PasswordSection />)
    fireEvent.change(screen.getByLabelText('New password'), {
      target: { value: 'a-long-password' }
    })
    fireEvent.change(screen.getByLabelText('Confirm new password'), {
      target: { value: 'a-long-password' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Set password' }))

    await waitFor(() => expect(mockUpdatePassword).toHaveBeenCalledWith('', 'a-long-password'))
    await waitFor(() => expect(mockReload).toHaveBeenCalled())
  })

  it('checks the new password before sending it', async () => {
    state(false, [])
    render(<PasswordSection />)
    const fill = (a: string, b: string) => {
      fireEvent.change(screen.getByLabelText('New password'), { target: { value: a } })
      fireEvent.change(screen.getByLabelText('Confirm new password'), { target: { value: b } })
      fireEvent.click(screen.getByRole('button', { name: 'Set password' }))
    }

    fill('a-long-password', 'different-one')
    expect(await screen.findByText('Passwords do not match.')).toBeInTheDocument()
    fill('short', 'short')
    expect(await screen.findByText('Password must be at least 8 characters.')).toBeInTheDocument()
    fill('é'.repeat(37), 'é'.repeat(37))
    expect(await screen.findByText('Password must be at most 72 bytes.')).toBeInTheDocument()
    expect(mockUpdatePassword).not.toHaveBeenCalled()
  })
})
