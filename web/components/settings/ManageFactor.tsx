import { useState } from 'react'
import { mutate } from 'swr'
import { ConnectError } from '@connectrpc/connect'
import { useMFAUnenroll, useRegenerateRecoveryCodes } from '@/hooks/useAuth'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { swrKeys } from '@/lib/swrKeys'

interface Props {
  busy: boolean
  setBusy: (busy: boolean) => void
  setError: (message: string) => void
  onRecoveryCodes: (codes: string[]) => void
}

/** Manages an enabled factor: new recovery codes, or turning it off. */
export function ManageFactor({ busy, setBusy, setError, onRecoveryCodes }: Props) {
  const mfaUnenroll = useMFAUnenroll()
  const regenerateRecoveryCodes = useRegenerateRecoveryCodes()
  // Step-up code for managing an enabled factor.
  const [factorCode, setFactorCode] = useState('')
  const [confirmingMfaDisable, setConfirmingMfaDisable] = useState(false)
  const [recoveryCodesError, setRecoveryCodesError] = useState('')

  async function handleRegenerateRecoveryCodes() {
    setBusy(true)
    setRecoveryCodesError('')
    try {
      const res = await regenerateRecoveryCodes(factorCode)
      onRecoveryCodes(res.recoveryCodes)
      setFactorCode('')
    } catch (err) {
      if (err instanceof ConnectError) {
        setRecoveryCodesError(err.message)
      } else {
        setRecoveryCodesError('Failed to regenerate recovery codes.')
      }
    } finally {
      setBusy(false)
    }
  }

  async function handleMFADisable() {
    setBusy(true)
    setError('')
    try {
      await mfaUnenroll(factorCode)
      setFactorCode('')
      await mutate(swrKeys.currentUser)
    } catch (err) {
      if (err instanceof ConnectError) {
        setError(err.message)
      } else {
        setError('Failed to disable MFA.')
      }
    } finally {
      setBusy(false)
      setConfirmingMfaDisable(false)
    }
  }

  return (
    <div className="space-y-3">
      <p className="text-sm text-subtle">
        Two-factor authentication is <span className="font-medium text-fg">enabled</span>.
      </p>
      {recoveryCodesError && <Alert tone="danger">{recoveryCodesError}</Alert>}
      <Field label="Authenticator or recovery code" htmlFor="factor_code">
        <Input
          id="factor_code"
          type="text"
          autoComplete="one-time-code"
          value={factorCode}
          onChange={(e) => setFactorCode(e.target.value.trim())}
        />
      </Field>
      <div className="flex flex-wrap gap-2">
        <Button
          variant="secondary"
          onClick={handleRegenerateRecoveryCodes}
          disabled={busy || !factorCode}
        >
          {busy ? 'Generating…' : 'Regenerate recovery codes'}
        </Button>
        <Button
          variant="destructive"
          onClick={() => setConfirmingMfaDisable(true)}
          disabled={busy || !factorCode}
        >
          Disable MFA
        </Button>
      </div>
      <ConfirmDialog
        open={confirmingMfaDisable}
        onOpenChange={setConfirmingMfaDisable}
        title="Disable two-factor authentication?"
        description="Signing in will need only your password, and your recovery codes stop working."
        confirmLabel="Disable MFA"
        pendingLabel="Disabling…"
        destructive
        pending={busy}
        onConfirm={() => void handleMFADisable()}
      />
    </div>
  )
}
