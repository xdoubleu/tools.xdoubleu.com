import { useState } from 'react'
import { ConnectError } from '@connectrpc/connect'
import { useUpdatePassword } from '@/hooks/useAuth'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SettingsSection } from '@/components/ui/settings-section'

export function ChangePasswordSection() {
  const updatePassword = useUpdatePassword()
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [pwSaving, setPwSaving] = useState(false)
  const [pwSaved, setPwSaved] = useState(false)
  const [pwError, setPwError] = useState('')

  async function handlePasswordSave(e: React.FormEvent) {
    e.preventDefault()
    setPwSaved(false)
    setPwError('')
    if (newPassword !== confirmPassword) {
      setPwError('Passwords do not match.')
      return
    }
    if (newPassword.length < 8) {
      setPwError('Password must be at least 8 characters.')
      return
    }
    if (new TextEncoder().encode(newPassword).length > 72) {
      setPwError('Password must be at most 72 bytes.')
      return
    }
    setPwSaving(true)
    try {
      await updatePassword(currentPassword, newPassword)
      setPwSaved(true)
      setCurrentPassword('')
      setNewPassword('')
      setConfirmPassword('')
    } catch (err) {
      if (err instanceof ConnectError) {
        setPwError(err.message)
      } else {
        setPwError('Failed to update password.')
      }
    } finally {
      setPwSaving(false)
    }
  }

  return (
    <SettingsSection title="Change password">
      {pwSaved && <Alert tone="success">Password updated successfully.</Alert>}
      {pwError && <Alert tone="danger">{pwError}</Alert>}

      <form onSubmit={handlePasswordSave} className="space-y-3">
        <Field label="Current password" htmlFor="current_password">
          <Input
            id="current_password"
            type="password"
            autoComplete="current-password"
            value={currentPassword}
            onChange={(e) => setCurrentPassword(e.target.value)}
            required
          />
        </Field>
        <Field label="New password" htmlFor="new_password">
          <Input
            id="new_password"
            type="password"
            autoComplete="new-password"
            value={newPassword}
            onChange={(e) => setNewPassword(e.target.value)}
            required
          />
        </Field>
        <Field label="Confirm new password" htmlFor="confirm_password">
          <Input
            id="confirm_password"
            type="password"
            autoComplete="new-password"
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            required
          />
        </Field>
        <Button type="submit" disabled={pwSaving}>
          {pwSaving ? 'Updating…' : 'Update password'}
        </Button>
      </form>
    </SettingsSection>
  )
}
