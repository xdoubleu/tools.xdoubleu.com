import { useEffect, useRef, useState } from 'react'
import { Link } from '@/components/ui/link'
import { useRouter, useSearchParams } from '@/hooks/navigation'
import { ConnectError } from '@connectrpc/connect'
import { passkeysSupported, useRedeemSignUp, useSignUp } from '@/hooks/useAuth'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

type State = 'opening' | 'form' | 'invalid'

/** Opens the emailed link, then creates the passkey that creates the account. */
export default function SignUpCompletePage() {
  const redeem = useRedeemSignUp()
  const signUp = useSignUp()
  const router = useRouter()
  const token = useSearchParams().get('token')

  const [state, setState] = useState<State>(token ? 'opening' : 'invalid')
  const [email, setEmail] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // The link works once: don't spend it twice when effects run again.
  const opened = useRef(false)

  useEffect(() => {
    if (!token || opened.current) return
    opened.current = true
    redeem(token).then(
      (verified) => {
        setEmail(verified)
        setState('form')
      },
      (err) => {
        setError(err instanceof ConnectError ? err.rawMessage : null)
        setState('invalid')
      }
    )
  }, [token, redeem])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await signUp()
      router.replace('/')
    } catch (err) {
      if (err instanceof ConnectError) {
        setError(err.rawMessage)
      } else if (err instanceof DOMException && err.name === 'NotAllowedError') {
        setError('The passkey prompt was cancelled.')
      } else {
        setError('Could not create the passkey.')
      }
      setBusy(false)
    }
  }

  return (
    <PageContainer size="centered">
      <PageHeader title="Create your passkey" />
      <Card>
        {state === 'opening' && <p className="text-sm text-subtle">Opening your link…</p>}

        {state === 'invalid' && (
          <div className="space-y-4">
            <Alert tone="danger">{error ?? 'Invalid or expired sign-up link.'}</Alert>
            <Button asChild variant="link" className="w-full">
              <Link href="/auth/sign-up">Request a new link</Link>
            </Button>
          </div>
        )}

        {state === 'form' && (
          <form onSubmit={handleSubmit} className="space-y-4">
            <p className="text-sm text-subtle">
              {email} is verified. Create a passkey to finish your account.
            </p>
            {!passkeysSupported() && (
              <Alert tone="warn">This browser can&apos;t create passkeys. Try another one.</Alert>
            )}
            {error && <Alert tone="danger">{error}</Alert>}

            <Button type="submit" disabled={busy || !passkeysSupported()} className="w-full">
              {busy ? 'Creating…' : 'Create passkey'}
            </Button>
          </form>
        )}
      </Card>
    </PageContainer>
  )
}
