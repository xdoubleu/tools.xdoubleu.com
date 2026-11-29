import { useState, useEffect, useRef } from 'react'
import { Link } from '@/components/ui/link'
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
import { PasskeyOffer } from '@/components/auth/PasskeyOffer'
import TodayView from '@/components/today/TodayView'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Checkbox } from '@/components/ui/checkbox'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { LoadingState } from '@/components/ui/states'
import { isSignedOut } from '@/lib/signIn'
import { ConnectError } from '@connectrpc/connect'

type AuthState = 'loading' | 'authenticated' | 'unauthenticated' | 'mfa-challenge' | 'passkey-offer'

// Same-origin-only `next` for post-sign-in redirects. The URL parser
// collapses `//evil.com` and `/\evil.com` to their real origin.
export function safeNext(): string {
  if (typeof window === 'undefined') return '/'
  const next = new URLSearchParams(window.location.search).get('next')
  if (!next) return '/'
  try {
    const resolved = new URL(next, window.location.origin)
    if (resolved.origin === window.location.origin) {
      return resolved.pathname + resolved.search + resolved.hash
    }
  } catch {
    // fall through to the default below
  }
  return '/'
}

export default function HomeClient() {
  const { data: lastUser, error, isLoading } = useCurrentUser()
  // SWR keeps the last user when a refetch fails; a signed-out answer means it's gone.
  const data = isSignedOut(error) ? undefined : lastUser
  const signIn = useSignIn()
  const mFAChallenge = useMFAChallenge()
  const passkeySignIn = usePasskeySignIn()
  const passkeyOffer = usePasskeyOffer()

  // A cached user shows the authenticated view straight away.
  const [authState, setAuthState] = useState<AuthState>(data ? 'authenticated' : 'loading')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [rememberMe, setRememberMe] = useState(true)
  const [showPassword, setShowPassword] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [signInError, setSignInError] = useState<string | null>(null)
  const [mfaCode, setMfaCode] = useState('')
  const [mfaError, setMfaError] = useState<string | null>(null)
  const [mfaSubmitting, setMfaSubmitting] = useState(false)
  const authStateRef = useRef(authState)
  authStateRef.current = authState
  const rememberMeRef = useRef(rememberMe)
  rememberMeRef.current = rememberMe
  // The pending autofill request; a modal passkey prompt supersedes it.
  const conditionalRef = useRef<AbortController | null>(null)

  useEffect(() => {
    if (!isLoading) {
      if (data) {
        if (
          authStateRef.current !== 'passkey-offer' &&
          typeof window !== 'undefined' &&
          new URLSearchParams(window.location.search).has('next')
        ) {
          window.location.href = safeNext()
          return
        }
        setAuthState((prev) => (prev === 'passkey-offer' ? prev : 'authenticated'))
      } else if (error) {
        setAuthState((prev) => (prev === 'mfa-challenge' ? prev : 'unauthenticated'))
      }
    }
  }, [isLoading, data, error])

  useEffect(() => {
    if (authState === 'mfa-challenge' && mfaCode.length === 6 && !mfaSubmitting) {
      handleMfaChallenge()
    }
  }, [mfaCode, authState, mfaSubmitting])

  useEffect(() => {
    if (authState !== 'unauthenticated') return
    const controller = new AbortController()
    conditionalRef.current = controller
    void (async () => {
      try {
        if (!(await conditionalPasskeyAvailable()) || controller.signal.aborted) return
        await passkeySignIn(rememberMeRef.current, {
          conditional: true,
          signal: controller.signal
        })
        window.location.href = safeNext()
      } catch {
        // Aborted, dismissed or refused: the form and the button remain.
      }
    })()
    return () => controller.abort()
  }, [authState])

  const handlePasskeySignIn = async () => {
    conditionalRef.current?.abort()
    setSubmitting(true)
    setSignInError(null)
    try {
      await passkeySignIn(rememberMe)
      window.location.href = safeNext()
    } catch (err) {
      if (err instanceof ConnectError) {
        setSignInError(err.message)
      } else if (!(err instanceof DOMException && err.name === 'NotAllowedError')) {
        setSignInError('Passkey sign-in failed.')
      }
    } finally {
      setSubmitting(false)
    }
  }

  // After a password sign-in, offer a first passkey before moving on; never blocks the sign-in.
  const continueAfterPasswordSignIn = async () => {
    if (passkeysSupported()) {
      try {
        if (await passkeyOffer()) {
          setAuthState('passkey-offer')
          return
        }
      } catch {
        // No offer is better than a failed sign-in.
      }
    }
    window.location.href = safeNext()
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setSubmitting(true)
    setSignInError(null)

    try {
      const res = await signIn(email, password, rememberMe, '')
      if (res.needsMfa) {
        setAuthState('mfa-challenge')
      } else if (typeof window !== 'undefined') {
        await continueAfterPasswordSignIn()
      }
    } catch (err) {
      if (err instanceof ConnectError) {
        setSignInError(err.message)
      } else {
        setSignInError('Sign-in failed.')
      }
    } finally {
      setSubmitting(false)
    }
  }

  const handleMfaChallenge = async () => {
    setMfaSubmitting(true)
    setMfaError(null)

    try {
      await mFAChallenge(mfaCode)
      if (typeof window !== 'undefined') {
        await continueAfterPasswordSignIn()
      }
    } catch (err) {
      if (err instanceof ConnectError) {
        setMfaError(err.message)
      } else {
        setMfaError('Challenge failed.')
      }
    } finally {
      setMfaSubmitting(false)
    }
  }

  // Without passkey support the password form is the only way in, so it is never hidden.
  const passkeyFirst = passkeySignInSupported()
  const passwordShown = showPassword || !passkeyFirst

  if (authState === 'loading') {
    return <LoadingState />
  }

  if (authState === 'authenticated' && data) {
    return (
      <>
        <PageHeader title="Today" />
        <TodayView />
      </>
    )
  }

  if (authState === 'passkey-offer') {
    return <PasskeyOffer onDone={() => (window.location.href = safeNext())} />
  }

  if (authState === 'mfa-challenge') {
    return (
      <PageContainer size="centered">
        <PageHeader
          title="Two-factor authentication"
          description="Enter the code from your authenticator app."
        />
        <Card>
          <div className="space-y-4">
            <Field label="Authenticator code" htmlFor="mfaChallengeCode">
              <Input
                id="mfaChallengeCode"
                type="text"
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={6}
                value={mfaCode}
                onChange={(e) => setMfaCode(e.target.value)}
              />
            </Field>
            {mfaError && <Alert tone="danger">{mfaError}</Alert>}
            <Button onClick={handleMfaChallenge} disabled={mfaSubmitting} className="w-full">
              {mfaSubmitting ? 'Verifying…' : 'Verify'}
            </Button>
          </div>
        </Card>
      </PageContainer>
    )
  }

  return (
    <PageContainer size="centered">
      <PageHeader title="Sign in" description="tools.xdoubleu.com" />
      <Card>
        <form onSubmit={handleSubmit} className="space-y-4">
          <Field label="Email" htmlFor="email">
            <Input
              id="email"
              type="email"
              autoComplete="username webauthn"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
            />
          </Field>

          {passkeyFirst && (
            <Button
              type="button"
              onClick={handlePasskeySignIn}
              disabled={submitting}
              className="w-full"
            >
              {submitting ? 'Signing in…' : 'Sign in with a passkey'}
            </Button>
          )}

          {passwordShown ? (
            <>
              <div>
                <Field label="Password" htmlFor="password">
                  <Input
                    id="password"
                    type="password"
                    autoComplete="current-password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    required
                  />
                </Field>
                <div className="mt-2 flex flex-wrap justify-end gap-x-2">
                  <Button asChild variant="link">
                    <Link href="/auth/forgot-password">Forgot password?</Link>
                  </Button>
                </div>
              </div>

              <Checkbox
                id="rememberMe"
                label="Remember me"
                checked={rememberMe}
                onChange={(e) => setRememberMe(e.target.checked)}
              />

              {signInError && <Alert tone="danger">{signInError}</Alert>}

              <Button
                type="submit"
                variant={passkeyFirst ? 'secondary' : 'default'}
                disabled={submitting}
                className="w-full"
              >
                {submitting ? 'Signing in…' : 'Sign in'}
              </Button>
            </>
          ) : (
            <>
              <Checkbox
                id="rememberMe"
                label="Remember me"
                checked={rememberMe}
                onChange={(e) => setRememberMe(e.target.checked)}
              />
              {signInError && <Alert tone="danger">{signInError}</Alert>}
              <Button
                type="button"
                variant="link"
                className="w-full"
                onClick={() => setShowPassword(true)}
              >
                Use a password
              </Button>
            </>
          )}

          <div className="flex flex-wrap justify-center gap-x-2">
            <Button asChild variant="link">
              <Link href="/auth/recover">Can&apos;t sign in?</Link>
            </Button>
            <Button asChild variant="link">
              <Link href="/auth/sign-up">Create an account</Link>
            </Button>
          </div>
        </form>
      </Card>
    </PageContainer>
  )
}
