import { useEffect, useRef, useState } from 'react'
import { Link } from '@/components/ui/link'
import { useRouter, useSearchParams } from '@/hooks/navigation'
import { ConnectError } from '@connectrpc/connect'
import { passkeysSupported, useRedeemPasskeyRecovery, useRegisterPasskey } from '@/hooks/useAuth'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

type State = 'opening' | 'form' | 'invalid'

/** Opens the emailed link, then asks for a name and creates the passkey that ends the recovery. */
export default function RecoverCompletePage() {
  const redeem = useRedeemPasskeyRecovery()
  const register = useRegisterPasskey()
  const router = useRouter()
  const token = useSearchParams().get('token')

  const [state, setState] = useState<State>(token ? 'opening' : 'invalid')
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // The link works once: don't spend it twice when effects run again.
  const opened = useRef(false)

  useEffect(() => {
    if (!token || opened.current) return
    opened.current = true
    redeem(token).then(
      () => setState('form'),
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
      await register(name.trim())
      router.replace('/')
    } catch (err) {
      if (err instanceof ConnectError) {
        setError(err.rawMessage)
      } else if (err instanceof DOMException && err.name === 'NotAllowedError') {
        setError('The passkey prompt was cancelled.')
      } else {
        setError('Could not add the passkey.')
      }
      setBusy(false)
    }
  }

  return (
    <PageContainer size="centered">
      <PageHeader title="Add a new passkey" />
      <Card>
        {state === 'opening' && <p className="text-sm text-subtle">Opening your link…</p>}

        {state === 'invalid' && (
          <div className="space-y-4">
            <Alert tone="danger">{error ?? 'Invalid or expired recovery link.'}</Alert>
            <Button asChild variant="link" className="w-full">
              <Link href="/auth/recover">Request a new link</Link>
            </Button>
          </div>
        )}

        {state === 'form' && (
          <form onSubmit={handleSubmit} className="space-y-4">
            {!passkeysSupported() && (
              <Alert tone="warn">This browser can&apos;t create passkeys. Try another one.</Alert>
            )}
            <Field label="Passkey name" htmlFor="passkey_name">
              <Input
                id="passkey_name"
                maxLength={64}
                placeholder="e.g. My phone"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
              />
            </Field>

            {error && <Alert tone="danger">{error}</Alert>}

            <Button type="submit" disabled={busy || !passkeysSupported()} className="w-full">
              {busy ? 'Adding…' : 'Create passkey'}
            </Button>
          </form>
        )}
      </Card>
    </PageContainer>
  )
}
