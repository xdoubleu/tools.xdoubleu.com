import { useState } from 'react'
import { mutate } from 'swr'
import { Code, ConnectError } from '@connectrpc/connect'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SettingsSection } from '@/components/ui/settings-section'
import { usePasskeys, useRemovePassword, useSignOut, useUpdatePassword } from '@/hooks/useAuth'
import { useRouter } from '@/hooks/navigation'
import { swrKeys } from '@/lib/swrKeys'

const REAUTH_HREF = `/auth/sign-in?next=${encodeURIComponent('/settings')}`

/** Removes the password once there is a passkey, and sets one again on a passwordless account. */
export function PasswordSection() {
  const { data, mutate: reload } = usePasskeys()
  const removePassword = useRemovePassword()
  const updatePassword = useUpdatePassword()
  const signOut = useSignOut()
  const router = useRouter()

  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [needsReauth, setNeedsReauth] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')

  if (!data) return null

  const run = async (action: () => Promise<unknown>, fallback: string) => {
    setBusy(true)
    setError('')
    setNeedsReauth(false)
    try {
      await action()
      await reload()
      await mutate(swrKeys.currentUser)
      return true
    } catch (err) {
      if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
        setNeedsReauth(true)
      } else if (err instanceof ConnectError) {
        setError(err.rawMessage)
      } else {
        setError(fallback)
      }
      return false
    } finally {
      setBusy(false)
    }
  }

  const confirmRemove = async () => {
    await run(removePassword, 'Could not remove the password.')
    setConfirming(false)
  }

  const savePassword = async (e: React.FormEvent) => {
    e.preventDefault()
    if (newPassword !== confirmPassword) {
      setError('Passwords do not match.')
      return
    }
    if (newPassword.length < 8) {
      setError('Password must be at least 8 characters.')
      return
    }
    if (new TextEncoder().encode(newPassword).length > 72) {
      setError('Password must be at most 72 bytes.')
      return
    }
    if (await run(() => updatePassword('', newPassword), 'Could not set the password.')) {
      setNewPassword('')
      setConfirmPassword('')
    }
  }

  const reauthenticate = async () => {
    await signOut()
    router.replace(REAUTH_HREF)
  }

  const canRemove = data.hasPassword && data.passkeys.length > 0

  if (data.hasPassword && !canRemove) return null

  return (
    <SettingsSection
      title={data.hasPassword ? 'Remove password' : 'Set a password'}
      description={
        data.hasPassword
          ? 'Sign in with your passkey only. Your two-factor setup is removed too, and you can set a password again any time.'
          : 'Your account has no password. Add one to sign in without a passkey too.'
      }
    >
      {error && <Alert tone="danger">{error}</Alert>}
      {needsReauth && (
        <Alert tone="warn">
          <p>For safety, this needs a sign-in within the last 5 minutes.</p>
          <Button variant="secondary" size="sm" onClick={() => void reauthenticate()}>
            Sign in again
          </Button>
        </Alert>
      )}

      {data.hasPassword ? (
        <Button variant="destructive" disabled={busy} onClick={() => setConfirming(true)}>
          Remove password
        </Button>
      ) : (
        <form onSubmit={(e) => void savePassword(e)} className="space-y-3">
          <Field label="New password" htmlFor="set_password">
            <Input
              id="set_password"
              type="password"
              autoComplete="new-password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              required
            />
          </Field>
          <Field label="Confirm new password" htmlFor="set_password_confirm">
            <Input
              id="set_password_confirm"
              type="password"
              autoComplete="new-password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              required
            />
          </Field>
          <Button type="submit" disabled={busy}>
            {busy ? 'Saving…' : 'Set password'}
          </Button>
        </form>
      )}

      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Remove your password?"
        description="You will sign in with a passkey only, and any two-factor setup is removed. If you lose your passkeys, recovery by email still works. You will be signed out on other devices."
        confirmLabel="Remove password"
        pendingLabel="Removing…"
        destructive
        pending={busy}
        onConfirm={() => void confirmRemove()}
      />
    </SettingsSection>
  )
}
