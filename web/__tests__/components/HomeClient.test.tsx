import { create } from '@bufbuild/protobuf'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { Code, ConnectError } from '@connectrpc/connect'
import HomeClient from '@/components/HomeClient'
import { GetCurrentUserResponseSchema } from '@/lib/gen/auth/v1/auth_pb'

vi.mock('@/hooks/useAuth', () => ({
  useCurrentUser: vi.fn(),
  useSignIn: vi.fn(),
  useMFAChallenge: vi.fn(),
  usePasskeySignIn: vi.fn(),
  usePasskeyOffer: vi.fn(),
  passkeysSupported: vi.fn(),
  passkeySignInSupported: vi.fn(),
  conditionalPasskeyAvailable: vi.fn()
}))

import {
  useCurrentUser,
  useSignIn,
  useMFAChallenge,
  usePasskeySignIn,
  usePasskeyOffer,
  passkeysSupported,
  passkeySignInSupported,
  conditionalPasskeyAvailable
} from '@/hooks/useAuth'

vi.mock('@/components/auth/PasskeyOffer', () => ({
  PasskeyOffer: () => <p>passkey offer</p>
}))
vi.mock('@/components/today/TodayView', () => ({ default: () => <p>today view</p> }))

const mockUseSettings = vi.mocked(useCurrentUser)
const mockUseSignIn = vi.mocked(useSignIn)
const mockUseMFAChallenge = vi.mocked(useMFAChallenge)

const mockUsePasskeySignIn = vi.mocked(usePasskeySignIn)
const mockPasskeySupported = vi.mocked(passkeySignInSupported)
const mockConditional = vi.mocked(conditionalPasskeyAvailable)
const mockUsePasskeyOffer = vi.mocked(usePasskeyOffer)
const mockPasskeysSupported = vi.mocked(passkeysSupported)

beforeEach(() => {
  vi.clearAllMocks()
  mockUsePasskeySignIn.mockReturnValue(vi.fn())
  mockPasskeySupported.mockReturnValue(false)
  mockConditional.mockResolvedValue(false)
  mockUsePasskeyOffer.mockReturnValue(vi.fn().mockResolvedValue(false))
  mockPasskeysSupported.mockReturnValue(false)
})

describe('HomeClient', () => {
  it('renders loading indicator when isLoading is true', () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: true,
      error: undefined
    })

    render(<HomeClient />)
    expect(screen.getByText('Loading…')).toBeInTheDocument()
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
  })

  it('renders the Today page when authenticated', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: create(GetCurrentUserResponseSchema, { role: 'admin', appAccess: [] }),
      isLoading: false,
      error: undefined
    })

    render(<HomeClient />)

    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 1, name: 'Today' })).toBeInTheDocument()
    })
    expect(screen.getByText('today view')).toBeInTheDocument()
    expect(screen.queryByRole('textbox', { name: /Email/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('textbox', { name: /Password/ })).not.toBeInTheDocument()
  })

  it('renders sign-in form when unauthenticated', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    render(<HomeClient />)

    await waitFor(() => {
      expect(screen.getByLabelText('Email')).toBeInTheDocument()
      expect(screen.getByLabelText('Password')).toBeInTheDocument()
      expect(screen.getByRole('button', { name: /Sign in/ })).toBeInTheDocument()
      expect(screen.queryByRole('link', { name: /Forgot password/i })).not.toBeInTheDocument()
      expect(screen.getByRole('link', { name: /Can't sign in/i })).toHaveAttribute(
        'href',
        '/auth/recover'
      )
      expect(screen.getByLabelText('Password')).toHaveAttribute('autocomplete', 'current-password')
    })
  })

  it('offers Pocket ID only where it is on', () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })
    const { unmount } = render(<HomeClient />)
    expect(screen.queryByRole('link', { name: 'Continue with Pocket ID' })).not.toBeInTheDocument()
    unmount()

    vi.stubGlobal('__ENV__', { API_URL: '/api', POCKET_ID: 'true' })
    render(<HomeClient />)
    expect(screen.getByRole('link', { name: 'Continue with Pocket ID' })).toHaveAttribute(
      'href',
      '/api/auth/pocket-id/start?next=%2F'
    )
    vi.unstubAllGlobals()
  })

  it('calls signIn with correct args on successful submission', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const mockSignIn = vi.fn().mockResolvedValue({})
    mockUseSignIn.mockReturnValue(mockSignIn)

    render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(mockSignIn).toHaveBeenCalledWith('test@example.com', 'password123', true, '')
    })
  })

  it('shows ConnectError message on sign-in failure', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const connectError = new ConnectError('Invalid credentials')
    const mockSignIn = vi.fn().mockRejectedValue(connectError)
    mockUseSignIn.mockReturnValue(mockSignIn)

    render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'wrong' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(screen.getByRole('alert', { hidden: false })).toHaveTextContent('Invalid credentials')
    })
  })

  it('shows "Sign-in failed." for generic errors', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const mockSignIn = vi.fn().mockRejectedValue(new Error('Network error'))
    mockUseSignIn.mockReturnValue(mockSignIn)

    render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Sign-in failed.')
    })
  })

  it('toggles rememberMe checkbox correctly', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const mockSignIn = vi.fn().mockResolvedValue({})
    mockUseSignIn.mockReturnValue(mockSignIn)

    render(<HomeClient />)

    const rememberMeCheckbox = screen.getByLabelText('Remember me')
    expect(rememberMeCheckbox).toBeChecked()

    fireEvent.click(rememberMeCheckbox)
    expect(rememberMeCheckbox).not.toBeChecked()

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(mockSignIn).toHaveBeenCalledWith('test@example.com', 'password123', false, '')
    })
  })

  it('disables submit button while submitting', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    let resolveSignIn: () => void
    const neverResolvingPromise = new Promise<void>((resolve) => {
      resolveSignIn = resolve
    })
    const mockSignIn = vi.fn().mockReturnValue(neverResolvingPromise)
    mockUseSignIn.mockReturnValue(mockSignIn)

    render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    expect(submitButton).not.toBeDisabled()

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(submitButton).toHaveTextContent('Signing in…')
      expect(submitButton).toBeDisabled()
    })

    resolveSignIn!()
  })

  it('redirects via safeNext instead of rendering the app grid when session recovers passively with a next param present (#1009)', async () => {
    window.history.pushState({}, '', '/auth/sign-in?next=%2Fsettings')

    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: true,
      error: undefined
    })

    const { rerender } = render(<HomeClient />)
    expect(screen.getByText('Loading…')).toBeInTheDocument()

    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: create(GetCurrentUserResponseSchema, { role: 'user', appAccess: [] }),
      isLoading: false,
      error: undefined
    })
    rerender(<HomeClient />)

    // jsdom can't spy on location.href; assert the early return instead (the
    // app grid never renders).
    await waitFor(() => {
      expect(screen.queryByRole('heading', { name: 'Account' })).not.toBeInTheDocument()
    })
    expect(screen.getByText('Loading…')).toBeInTheDocument()

    window.history.pushState({}, '', '/')
  })

  it('shows the sign-in form, not a redirect back, when an expired session left its user cached', async () => {
    window.history.pushState({}, '', '/auth/sign-in?next=%2Fsettings')

    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      // SWR keeps the last user when a revalidation fails.
      data: create(GetCurrentUserResponseSchema, { role: 'user', appAccess: [] }),
      isLoading: false,
      error: new ConnectError('not signed in', Code.Unauthenticated)
    })

    render(<HomeClient />)

    expect(await screen.findByLabelText('Email')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Account' })).not.toBeInTheDocument()

    window.history.pushState({}, '', '/')
  })

  it('renders Today (not a redirect) when session recovers passively with no next param', async () => {
    window.history.pushState({}, '', '/')

    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: create(GetCurrentUserResponseSchema, { role: 'user', appAccess: [] }),
      isLoading: false,
      error: undefined
    })

    render(<HomeClient />)

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Today' })).toBeInTheDocument()
    })
  })

  it('shows MFA challenge UI when needsMfa is true', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const mockSignIn = vi.fn().mockResolvedValue({ needsMfa: true })
    const mockMFAChallenge = vi.fn()

    mockUseSignIn.mockReturnValue(mockSignIn)
    mockUseMFAChallenge.mockReturnValue(mockMFAChallenge)

    render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(screen.getByText('Two-factor authentication')).toBeInTheDocument()
      expect(screen.getByText(/Enter the code from your authenticator app/)).toBeInTheDocument()
    })
  })

  it('calls mFAChallenge on successful MFA challenge', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const mockSignIn = vi.fn().mockResolvedValue({ needsMfa: true })
    const mockMFAChallenge = vi.fn().mockResolvedValue({})

    mockUseSignIn.mockReturnValue(mockSignIn)
    mockUseMFAChallenge.mockReturnValue(mockMFAChallenge)

    render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(screen.getByText('Two-factor authentication')).toBeInTheDocument()
    })

    const mfaChallengeInput = screen.getByLabelText('Authenticator code')
    const verifyButton = screen.getByRole('button', { name: /Verify/ })

    fireEvent.change(mfaChallengeInput, { target: { value: '654321' } })
    fireEvent.click(verifyButton)

    await waitFor(() => {
      expect(mockMFAChallenge).toHaveBeenCalledWith('654321')
    })
  })

  it('auto-submits MFA challenge when code reaches 6 digits', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const mockSignIn = vi.fn().mockResolvedValue({ needsMfa: true })
    const mockMFAChallenge = vi.fn().mockResolvedValue({})

    mockUseSignIn.mockReturnValue(mockSignIn)
    mockUseMFAChallenge.mockReturnValue(mockMFAChallenge)

    render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(screen.getByText('Two-factor authentication')).toBeInTheDocument()
    })

    const mfaChallengeInput = screen.getByLabelText('Authenticator code')
    fireEvent.change(mfaChallengeInput, { target: { value: '654321' } })

    await waitFor(() => {
      expect(mockMFAChallenge).toHaveBeenCalledWith('654321')
    })
  })

  it('shows ConnectError on failed MFA challenge', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const mockSignIn = vi.fn().mockResolvedValue({ needsMfa: true })
    const connectError = new ConnectError('Invalid code')
    const mockMFAChallenge = vi.fn().mockRejectedValue(connectError)

    mockUseSignIn.mockReturnValue(mockSignIn)
    mockUseMFAChallenge.mockReturnValue(mockMFAChallenge)

    render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(screen.getByText('Two-factor authentication')).toBeInTheDocument()
    })

    const mfaChallengeInput = screen.getByLabelText('Authenticator code')
    const verifyButton = screen.getByRole('button', { name: /Verify/ })

    fireEvent.change(mfaChallengeInput, { target: { value: '654321' } })
    fireEvent.click(verifyButton)

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Invalid code')
    })
  })

  it('shows generic error message on MFA challenge failure', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const mockSignIn = vi.fn().mockResolvedValue({ needsMfa: true })
    const mockMFAChallenge = vi.fn().mockRejectedValue(new Error('Network error'))

    mockUseSignIn.mockReturnValue(mockSignIn)
    mockUseMFAChallenge.mockReturnValue(mockMFAChallenge)

    render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(screen.getByText('Two-factor authentication')).toBeInTheDocument()
    })

    const mfaChallengeInput = screen.getByLabelText('Authenticator code')
    const verifyButton = screen.getByRole('button', { name: /Verify/ })

    fireEvent.change(mfaChallengeInput, { target: { value: '654321' } })
    fireEvent.click(verifyButton)

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Challenge failed.')
    })
  })

  it('auth error after mfa-challenge does not revert to sign-in form', async () => {
    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    const mockSignIn = vi.fn().mockResolvedValue({ needsMfa: true })
    const mockMFAChallenge = vi.fn().mockResolvedValue({})

    mockUseSignIn.mockReturnValue(mockSignIn)
    mockUseMFAChallenge.mockReturnValue(mockMFAChallenge)

    const { rerender } = render(<HomeClient />)

    const emailInput = screen.getByLabelText('Email')
    const passwordInput = screen.getByLabelText('Password')
    const submitButton = screen.getByRole('button', { name: /Sign in/ })

    fireEvent.change(emailInput, { target: { value: 'test@example.com' } })
    fireEvent.change(passwordInput, { target: { value: 'password123' } })
    fireEvent.click(submitButton)

    await waitFor(() => {
      expect(screen.getByText('Two-factor authentication')).toBeInTheDocument()
    })

    // @ts-expect-error -- mock returns partial hook response for test purposes
    mockUseSettings.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('401')
    })

    rerender(<HomeClient />)

    expect(screen.getByText('Two-factor authentication')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Sign in/ })).not.toBeInTheDocument()
  })

  describe('passkey sign-in', () => {
    const signedOut = () => {
      // @ts-expect-error -- mock returns partial hook response for test purposes
      mockUseSettings.mockReturnValue({
        data: undefined,
        isLoading: false,
        error: new Error('401')
      })
    }

    it('leads with the passkey and reveals the password field on request', async () => {
      mockPasskeySupported.mockReturnValue(true)
      render(<HomeClient />)

      expect(await screen.findByRole('button', { name: 'Sign in with a passkey' })).toBeEnabled()
      expect(screen.queryByLabelText('Password')).not.toBeInTheDocument()

      fireEvent.click(screen.getByRole('button', { name: 'Use a password instead' }))
      expect(screen.getByLabelText('Password')).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Sign in' })).toBeInTheDocument()

      fireEvent.click(screen.getByRole('button', { name: 'Use a passkey instead' }))
      expect(screen.queryByLabelText('Password')).not.toBeInTheDocument()
    })

    it('hides the button when the browser cannot sign in with a passkey', async () => {
      signedOut()
      render(<HomeClient />)
      await screen.findByLabelText('Email')
      expect(screen.queryByRole('button', { name: /passkey/i })).not.toBeInTheDocument()
    })

    it('signs in from the button with the remember-me choice', async () => {
      signedOut()
      mockPasskeySupported.mockReturnValue(true)
      const passkeySignIn = vi.fn().mockResolvedValue(undefined)
      mockUsePasskeySignIn.mockReturnValue(passkeySignIn)

      render(<HomeClient />)
      fireEvent.click(await screen.findByRole('button', { name: 'Sign in with a passkey' }))

      await waitFor(() => expect(passkeySignIn).toHaveBeenCalledWith(true))
    })

    it('shows a server refusal', async () => {
      signedOut()
      mockPasskeySupported.mockReturnValue(true)
      mockUsePasskeySignIn.mockReturnValue(
        vi.fn().mockRejectedValue(new ConnectError('passkey sign-in failed', Code.Unauthenticated))
      )

      render(<HomeClient />)
      fireEvent.click(await screen.findByRole('button', { name: 'Sign in with a passkey' }))

      expect(await screen.findByText(/passkey sign-in failed/)).toBeInTheDocument()
    })

    it('says nothing when the person dismisses the prompt', async () => {
      signedOut()
      mockPasskeySupported.mockReturnValue(true)
      mockUsePasskeySignIn.mockReturnValue(
        vi.fn().mockRejectedValue(new DOMException('cancelled', 'NotAllowedError'))
      )

      render(<HomeClient />)
      fireEvent.click(await screen.findByRole('button', { name: 'Sign in with a passkey' }))

      await waitFor(() =>
        expect(screen.getByRole('button', { name: 'Sign in with a passkey' })).toBeEnabled()
      )
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    it('offers passkeys in the email autofill when the browser supports it', async () => {
      signedOut()
      mockConditional.mockResolvedValue(true)
      const passkeySignIn = vi.fn().mockReturnValue(new Promise(() => {}))
      mockUsePasskeySignIn.mockReturnValue(passkeySignIn)

      render(<HomeClient />)

      await waitFor(() =>
        expect(passkeySignIn).toHaveBeenCalledWith(
          true,
          expect.objectContaining({ conditional: true })
        )
      )
      expect(screen.getByLabelText('Email')).toHaveAttribute('autocomplete', 'username webauthn')
    })
  })

  describe('passkey offer after password sign-in', () => {
    const signInWith = async (signInResult: object) => {
      // @ts-expect-error -- mock returns partial hook response for test purposes
      mockUseSettings.mockReturnValue({
        data: undefined,
        isLoading: false,
        error: new Error('401')
      })
      mockUseSignIn.mockReturnValue(vi.fn().mockResolvedValue(signInResult))
      render(<HomeClient />)
      fireEvent.change(await screen.findByLabelText('Email'), { target: { value: 'a@b.c' } })
      fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'password123' } })
      fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    }

    it('shows the offer when the server asks for one', async () => {
      mockPasskeysSupported.mockReturnValue(true)
      const offer = vi.fn().mockResolvedValue(true)
      mockUsePasskeyOffer.mockReturnValue(offer)

      await signInWith({})

      expect(await screen.findByText('passkey offer')).toBeInTheDocument()
      expect(offer).toHaveBeenCalledTimes(1)
    })

    it('shows the offer after the MFA step too', async () => {
      mockPasskeysSupported.mockReturnValue(true)
      mockUsePasskeyOffer.mockReturnValue(vi.fn().mockResolvedValue(true))
      mockUseMFAChallenge.mockReturnValue(vi.fn().mockResolvedValue({}))

      await signInWith({ needsMfa: true })
      fireEvent.change(await screen.findByLabelText('Authenticator code'), {
        target: { value: '123456' }
      })

      expect(await screen.findByText('passkey offer')).toBeInTheDocument()
    })

    it.each([
      ['declines', vi.fn().mockResolvedValue(false), true],
      ['fails', vi.fn().mockRejectedValue(new Error('boom')), true],
      ['is unsupported by the browser', vi.fn().mockResolvedValue(true), false]
    ])('continues without it when the server %s', async (_name, offer, supported) => {
      mockPasskeysSupported.mockReturnValue(supported)
      mockUsePasskeyOffer.mockReturnValue(offer)

      await signInWith({})

      await waitFor(() => expect(mockUseSignIn.mock.results[0].value).toHaveBeenCalled())
      await waitFor(() => expect(offer).toHaveBeenCalledTimes(supported ? 1 : 0))
      expect(screen.queryByText('passkey offer')).not.toBeInTheDocument()
    })

    it('is not asked for after a passkey sign-in', async () => {
      // @ts-expect-error -- mock returns partial hook response for test purposes
      mockUseSettings.mockReturnValue({
        data: undefined,
        isLoading: false,
        error: new Error('401')
      })
      mockPasskeySupported.mockReturnValue(true)
      mockPasskeysSupported.mockReturnValue(true)
      const offer = vi.fn().mockResolvedValue(true)
      mockUsePasskeyOffer.mockReturnValue(offer)
      mockUsePasskeySignIn.mockReturnValue(vi.fn().mockResolvedValue(undefined))

      render(<HomeClient />)
      fireEvent.click(await screen.findByRole('button', { name: 'Sign in with a passkey' }))

      await waitFor(() => expect(mockUsePasskeySignIn.mock.results[0].value).toHaveBeenCalled())
      expect(offer).not.toHaveBeenCalled()
    })
  })
})
