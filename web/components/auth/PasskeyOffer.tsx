import { useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { useDismissPasskeyOffer, useRegisterPasskey } from '@/hooks/useAuth'

type PasskeyOfferProps = { onDone: () => void }

/** Offered once after a password sign-in. Never forced: "Not now" snoozes it and either button continues to `onDone`. */
export function PasskeyOffer({ onDone }: PasskeyOfferProps) {
  const register = useRegisterPasskey()
  const dismiss = useDismissPasskeyOffer()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const create = async () => {
    setBusy(true)
    setError('')
    try {
      await register()
      onDone()
    } catch (err) {
      const cancelled = err instanceof DOMException && err.name === 'NotAllowedError'
      setError(
        cancelled
          ? 'The passkey prompt was cancelled.'
          : 'Could not create the passkey. You can add one later in settings.'
      )
      setBusy(false)
    }
  }

  const notNow = async () => {
    setBusy(true)
    try {
      await dismiss()
    } catch {
      // Not recording the snooze only means the offer comes back sooner.
    }
    onDone()
  }

  return (
    <PageContainer size="centered">
      <PageHeader
        title="Sign in faster with a passkey"
        description="Use your fingerprint, face or a security key instead of typing your password. Your password keeps working."
      />
      <Card>
        <div className="space-y-4">
          {error && <Alert tone="danger">{error}</Alert>}
          <Button onClick={() => void create()} disabled={busy} className="w-full">
            {busy ? 'Waiting…' : 'Create passkey'}
          </Button>
          <Button
            variant="secondary"
            onClick={() => void notNow()}
            disabled={busy}
            className="w-full"
          >
            Not now
          </Button>
        </div>
      </Card>
    </PageContainer>
  )
}
