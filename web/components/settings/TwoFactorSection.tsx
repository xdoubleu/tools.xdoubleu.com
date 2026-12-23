import { useState } from 'react'
import { mutate } from 'swr'
import { ConnectError } from '@connectrpc/connect'
import { useMFAEnroll, useMFAEnrollVerify } from '@/hooks/useAuth'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SettingsSection } from '@/components/ui/settings-section'
import { ManageFactor } from '@/components/settings/ManageFactor'
import RecoveryCodesDialog from '@/components/settings/RecoveryCodesDialog'
import { swrKeys } from '@/lib/swrKeys'

type MFAEnrollState = 'idle' | 'qr' | 'done'

type TwoFactorSectionProps = { hasMFA: boolean }

export function TwoFactorSection({ hasMFA }: TwoFactorSectionProps) {
  const mfaEnroll = useMFAEnroll()
  const mfaEnrollVerify = useMFAEnrollVerify()

  const [mfaState, setMfaState] = useState<MFAEnrollState>('idle')
  const [enrolment, setEnrolment] = useState({ qrSvg: '', secret: '', factorId: '' })
  const [mfaCode, setMfaCode] = useState('')
  const [mfaBusy, setMfaBusy] = useState(false)
  const [mfaError, setMfaMfaError] = useState('')
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null)

  async function handleMFAEnable() {
    setMfaBusy(true)
    setMfaMfaError('')
    try {
      const res = await mfaEnroll()
      setEnrolment(res)
      setMfaState('qr')
    } catch (err) {
      if (err instanceof ConnectError) {
        setMfaMfaError(err.message)
      } else {
        setMfaMfaError('Failed to start MFA enrollment.')
      }
    } finally {
      setMfaBusy(false)
    }
  }

  async function handleMFAVerify(e: React.FormEvent) {
    e.preventDefault()
    setMfaBusy(true)
    setMfaMfaError('')
    try {
      const res = await mfaEnrollVerify(enrolment.factorId, mfaCode)
      await mutate(swrKeys.currentUser)
      setMfaState('done')
      if (res.recoveryCodes.length > 0) setRecoveryCodes(res.recoveryCodes)
    } catch (err) {
      if (err instanceof ConnectError) {
        setMfaMfaError(err.message)
      } else {
        setMfaMfaError('Invalid code. Please try again.')
      }
    } finally {
      setMfaBusy(false)
    }
  }

  // Stryker disable next-line StringLiteral: any non-enrolling state shows the start button
  const cancelMfa = () => setMfaState('idle')

  return (
    <>
      <SettingsSection title="Two-factor authentication">
        {mfaError && <Alert tone="danger">{mfaError}</Alert>}

        {mfaState === 'done' && (
          <Alert tone="success">Two-factor authentication enabled successfully.</Alert>
        )}

        {hasMFA && mfaState === 'idle' ? (
          <ManageFactor
            busy={mfaBusy}
            setBusy={setMfaBusy}
            setError={setMfaMfaError}
            onRecoveryCodes={setRecoveryCodes}
          />
        ) : mfaState === 'qr' ? (
          <div className="ph-no-capture space-y-4">
            <p className="text-sm text-subtle">
              Scan this QR code with your authenticator app, then enter the 6-digit code below.
            </p>
            <div
              className="w-48 rounded-xl border border-border bg-white p-2"
              dangerouslySetInnerHTML={{ __html: enrolment.qrSvg }}
            />
            <p className="text-xs text-muted">
              Can&apos;t scan? Enter this key manually:{' '}
              <span className="font-mono text-fg">{enrolment.secret}</span>
            </p>
            <form onSubmit={handleMFAVerify} className="space-y-3">
              <Field label="Authenticator code" htmlFor="mfa_code">
                <Input
                  id="mfa_code"
                  type="text"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  maxLength={6}
                  value={mfaCode}
                  onChange={(e) => setMfaCode(e.target.value)}
                  required
                />
              </Field>
              <div className="flex flex-wrap gap-2">
                <Button type="submit" disabled={mfaBusy || mfaCode.length < 6}>
                  {mfaBusy ? 'Verifying…' : 'Verify & enable'}
                </Button>
                <Button type="button" variant="ghost" onClick={cancelMfa}>
                  Cancel
                </Button>
              </div>
            </form>
          </div>
        ) : !hasMFA && mfaState !== 'done' ? (
          <div className="space-y-3">
            <p className="text-sm text-subtle">
              Two-factor authentication is disabled. Enable it for additional security.
            </p>
            <Button onClick={handleMFAEnable} disabled={mfaBusy}>
              {mfaBusy ? 'Loading…' : 'Enable MFA'}
            </Button>
          </div>
        ) : null}
      </SettingsSection>
      {recoveryCodes && (
        <RecoveryCodesDialog codes={recoveryCodes} onDismiss={() => setRecoveryCodes(null)} />
      )}
    </>
  )
}
