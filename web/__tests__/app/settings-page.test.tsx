import { render, screen, fireEvent, waitFor, within } from '@testing-library/react'
import { ConnectError, Code } from '@connectrpc/connect'

const mockUseCurrentUser = vi.fn()
const mockUsePasskeys = vi.fn()
const mockUpdatePassword = vi.fn()
const mockMFAEnroll = vi.fn()
const mockMFAEnrollVerify = vi.fn()
const mockMFAUnenroll = vi.fn()
const mockRegenerateRecoveryCodes = vi.fn()
const mockMutate = vi.fn()

vi.mock('swr', () => ({ mutate: (...args: unknown[]) => mockMutate(...args) }))

vi.mock('@/hooks/useAuth', () => ({
  useCurrentUser: () => mockUseCurrentUser(),
  usePasskeys: () => mockUsePasskeys(),
  useUpdatePassword: () => mockUpdatePassword,
  useMFAEnroll: () => mockMFAEnroll,
  useMFAEnrollVerify: () => mockMFAEnrollVerify,
  useMFAUnenroll: () => mockMFAUnenroll,
  useRegenerateRecoveryCodes: () => mockRegenerateRecoveryCodes,
  useSetTabPins: () => vi.fn()
}))

vi.mock('@/components/settings/PasskeyBanner', () => ({ PasskeyBanner: () => null }))
vi.mock('@/components/settings/PasskeysSection', () => ({ PasskeysSection: () => null }))
vi.mock('@/components/settings/PasswordSection', () => ({ PasswordSection: () => null }))

vi.mock('@/components/settings/PocketIdSection', () => ({
  PocketIdSection: () => <p>pocket id section</p>
}))

vi.mock('@/lib/env', () => ({
  getRelease: vi.fn(() => ''),
  pocketIdEnabled: vi.fn(() => false)
}))

import SettingsPage from '@/app/settings/page'
import { getRelease, pocketIdEnabled } from '@/lib/env'

const confirmInDialog = (name: string) =>
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name }))

describe('SettingsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockUsePasskeys.mockReturnValue({ data: { passkeys: [], hasPassword: true } })
    mockUseCurrentUser.mockReturnValue({
      data: { role: 'user', appAccess: [], hasMfa: false, displayName: 'Alice' },
      isLoading: false
    })
  })

  it('shows the short release hash, or no About section without one', () => {
    vi.mocked(getRelease).mockReturnValue('abcdef1234567890')
    const { unmount } = render(<SettingsPage />)
    expect(screen.getByText('Release abcdef1')).toBeInTheDocument()
    unmount()

    vi.mocked(getRelease).mockReturnValue('')
    render(<SettingsPage />)
    expect(screen.queryByText(/^Release /)).not.toBeInTheDocument()
  })

  it('offers linking Pocket ID only where it is on', () => {
    const { unmount } = render(<SettingsPage />)
    expect(screen.queryByText('pocket id section')).not.toBeInTheDocument()
    unmount()

    vi.mocked(pocketIdEnabled).mockReturnValueOnce(true)
    render(<SettingsPage />)
    expect(screen.getByText('pocket id section')).toBeInTheDocument()
  })

  it('hides the password and two-factor sections for a passwordless account', () => {
    mockUsePasskeys.mockReturnValue({ data: { passkeys: [{ id: 'p1' }], hasPassword: false } })
    render(<SettingsPage />)
    expect(screen.queryByText('Change password')).not.toBeInTheDocument()
    expect(screen.queryByText('Two-factor authentication')).not.toBeInTheDocument()
  })

  it('needs a full six-digit code to verify MFA, and cancels back to the start', async () => {
    mockMFAEnroll.mockResolvedValue({ qrSvg: '<svg></svg>', secret: 'SECRET', factorId: 'f1' })
    render(<SettingsPage />)
    fireEvent.click(screen.getByRole('button', { name: 'Enable MFA' }))
    await screen.findByLabelText('Authenticator code')

    const verify = screen.getByRole('button', { name: 'Verify & enable' })
    fireEvent.change(screen.getByLabelText('Authenticator code'), { target: { value: '12345' } })
    expect(verify).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Authenticator code'), { target: { value: '123456' } })
    expect(verify).toBeEnabled()

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.getByRole('button', { name: 'Enable MFA' })).toBeInTheDocument()
  })

  it('shows an error instead of loading forever when the current user fails to load', () => {
    mockUseCurrentUser.mockReturnValue({
      data: undefined,
      error: new Error('nope'),
      isLoading: false
    })
    render(<SettingsPage />)
    expect(screen.getByRole('alert')).toHaveTextContent('Failed to load your account.')
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument()
  })

  it('shows a loading state while the current user is loading', () => {
    mockUseCurrentUser.mockReturnValue({ data: undefined, isLoading: true })
    render(<SettingsPage />)
    expect(screen.getByText('Loading…')).toBeInTheDocument()
  })

  it('shows the passive analytics/session-recording disclosure with no opt-out', () => {
    render(<SettingsPage />)
    expect(
      screen.getByText('Usage analytics and session recording are enabled to help improve the app.')
    ).toBeInTheDocument()
  })

  describe('MFA enrollment recovery codes', () => {
    it('shows the recovery codes dialog after enrollment returns codes', async () => {
      mockMFAEnroll.mockResolvedValue({ qrSvg: '<svg></svg>', secret: 'SECRET', factorId: 'f1' })
      mockMFAEnrollVerify.mockResolvedValue({ recoveryCodes: ['aaaa-bbbb', 'cccc-dddd'] })
      render(<SettingsPage />)

      fireEvent.click(screen.getByRole('button', { name: 'Enable MFA' }))
      await screen.findByLabelText('Authenticator code')

      fireEvent.change(screen.getByLabelText('Authenticator code'), {
        target: { value: '123456' }
      })
      fireEvent.click(screen.getByRole('button', { name: 'Verify & enable' }))

      expect(await screen.findByText('Save your recovery codes')).toBeInTheDocument()
      expect(screen.getByText('aaaa-bbbb')).toBeInTheDocument()
      expect(screen.getByText('cccc-dddd')).toBeInTheDocument()
    })

    it('does not show the dialog when enrollment returns no recovery codes', async () => {
      mockMFAEnroll.mockResolvedValue({ qrSvg: '<svg></svg>', secret: 'SECRET', factorId: 'f1' })
      mockMFAEnrollVerify.mockResolvedValue({ recoveryCodes: [] })
      render(<SettingsPage />)

      fireEvent.click(screen.getByRole('button', { name: 'Enable MFA' }))
      await screen.findByLabelText('Authenticator code')

      fireEvent.change(screen.getByLabelText('Authenticator code'), {
        target: { value: '123456' }
      })
      fireEvent.click(screen.getByRole('button', { name: 'Verify & enable' }))

      await screen.findByText('Two-factor authentication enabled successfully.')
      expect(screen.queryByText('Save your recovery codes')).not.toBeInTheDocument()
    })

    it('requires the confirmation checkbox before the dialog can be dismissed', async () => {
      mockMFAEnroll.mockResolvedValue({ qrSvg: '<svg></svg>', secret: 'SECRET', factorId: 'f1' })
      mockMFAEnrollVerify.mockResolvedValue({ recoveryCodes: ['aaaa-bbbb'] })
      render(<SettingsPage />)

      fireEvent.click(screen.getByRole('button', { name: 'Enable MFA' }))
      await screen.findByLabelText('Authenticator code')
      fireEvent.change(screen.getByLabelText('Authenticator code'), {
        target: { value: '123456' }
      })
      fireEvent.click(screen.getByRole('button', { name: 'Verify & enable' }))
      await screen.findByText('Save your recovery codes')

      const doneButton = screen.getByRole('button', { name: 'Done' })
      expect(doneButton).toBeDisabled()

      fireEvent.click(screen.getByLabelText("I've saved these recovery codes somewhere safe."))
      expect(doneButton).toBeEnabled()

      fireEvent.click(doneButton)
      await waitFor(() => {
        expect(screen.queryByText('Save your recovery codes')).not.toBeInTheDocument()
      })
    })
  })

  it('changes the password with the current password', async () => {
    mockUpdatePassword.mockResolvedValue({})
    render(<SettingsPage />)

    fireEvent.change(screen.getByLabelText('Current password'), { target: { value: 'old-pass' } })
    fireEvent.change(screen.getByLabelText('New password'), { target: { value: 'new-password' } })
    fireEvent.change(screen.getByLabelText('Confirm new password'), {
      target: { value: 'new-password' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Update password' }))

    expect(await screen.findByText('Password updated successfully.')).toBeInTheDocument()
    expect(mockUpdatePassword).toHaveBeenCalledWith('old-pass', 'new-password')
    expect(screen.getByLabelText('Current password')).toHaveValue('')
  })

  it('shows the api error when the current password is wrong', async () => {
    mockUpdatePassword.mockRejectedValue(
      new ConnectError('current password or code is incorrect', Code.PermissionDenied)
    )
    render(<SettingsPage />)

    fireEvent.change(screen.getByLabelText('Current password'), { target: { value: 'wrong' } })
    fireEvent.change(screen.getByLabelText('New password'), { target: { value: 'new-password' } })
    fireEvent.change(screen.getByLabelText('Confirm new password'), {
      target: { value: 'new-password' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Update password' }))

    expect(await screen.findByText(/current password or code is incorrect/)).toBeInTheDocument()
  })

  it.each([
    ['too short', 'short', 'Password must be at least 8 characters.'],
    ['over 72 bytes', 'a'.repeat(73), 'Password must be at most 72 bytes.']
  ])('rejects a password that is %s', async (_label, value, message) => {
    mockUpdatePassword.mockClear()
    render(<SettingsPage />)

    fireEvent.change(screen.getByLabelText('Current password'), { target: { value: 'old-pass' } })
    fireEvent.change(screen.getByLabelText('New password'), { target: { value } })
    fireEvent.change(screen.getByLabelText('Confirm new password'), { target: { value } })
    fireEvent.click(screen.getByRole('button', { name: 'Update password' }))

    expect(await screen.findByText(message)).toBeInTheDocument()
    expect(mockUpdatePassword).not.toHaveBeenCalled()
  })

  describe('regenerating recovery codes', () => {
    beforeEach(() => {
      mockUseCurrentUser.mockReturnValue({
        data: { role: 'user', appAccess: [], hasMfa: true, displayName: 'Alice' },
        isLoading: false
      })
    })

    function enterFactorCode() {
      fireEvent.change(screen.getByLabelText('Authenticator or recovery code'), {
        target: { value: ' 123456 ' }
      })
    }

    it('needs a code before managing the factor', () => {
      render(<SettingsPage />)
      expect(screen.getByRole('button', { name: 'Regenerate recovery codes' })).toBeDisabled()
      expect(screen.getByRole('button', { name: 'Disable MFA' })).toBeDisabled()
    })

    it('shows the recovery codes dialog on success', async () => {
      mockRegenerateRecoveryCodes.mockResolvedValue({ recoveryCodes: ['new-code-1'] })
      render(<SettingsPage />)

      enterFactorCode()
      fireEvent.click(screen.getByRole('button', { name: 'Regenerate recovery codes' }))

      expect(await screen.findByText('Save your recovery codes')).toBeInTheDocument()
      expect(screen.getByText('new-code-1')).toBeInTheDocument()
      expect(mockRegenerateRecoveryCodes).toHaveBeenCalledWith('123456')
    })

    it('disables MFA with the step-up code', async () => {
      mockMFAUnenroll.mockResolvedValue({})
      render(<SettingsPage />)

      enterFactorCode()
      fireEvent.click(screen.getByRole('button', { name: 'Disable MFA' }))
      confirmInDialog('Disable MFA')

      await waitFor(() => expect(mockMFAUnenroll).toHaveBeenCalledWith('123456'))
    })

    it('shows an error when disabling fails', async () => {
      mockMFAUnenroll.mockRejectedValue(new Error('boom'))
      render(<SettingsPage />)

      enterFactorCode()
      fireEvent.click(screen.getByRole('button', { name: 'Disable MFA' }))
      confirmInDialog('Disable MFA')

      expect(await screen.findByText('Failed to disable MFA.')).toBeInTheDocument()
      await waitFor(() =>
        expect(
          screen.queryByRole('dialog', { name: 'Disable two-factor authentication?' })
        ).not.toBeInTheDocument()
      )
    })

    it('shows an error when regenerating fails', async () => {
      mockRegenerateRecoveryCodes.mockRejectedValue(new Error('boom'))
      render(<SettingsPage />)

      enterFactorCode()
      fireEvent.click(screen.getByRole('button', { name: 'Regenerate recovery codes' }))

      expect(await screen.findByText('Failed to regenerate recovery codes.')).toBeInTheDocument()
    })
  })
})
