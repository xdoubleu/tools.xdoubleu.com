import { useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { passkeysSupported, usePasskeys } from '@/hooks/useAuth'

export const PASSKEY_BANNER_DISMISSED_KEY = 'passkeyBannerDismissed'

/** Nudges an account without a passkey toward adding one; dismissing hides it on this device. */
export function PasskeyBanner() {
  const { data: passkeys } = usePasskeys()
  const [dismissed, setDismissed] = useState(
    () => localStorage.getItem(PASSKEY_BANNER_DISMISSED_KEY) === '1'
  )

  if (dismissed || !passkeys || passkeys.length > 0 || !passkeysSupported()) return null

  const dismiss = () => {
    localStorage.setItem(PASSKEY_BANNER_DISMISSED_KEY, '1')
    setDismissed(true)
  }

  return (
    <Alert tone="info" className="flex flex-wrap items-center gap-2">
      <p className="min-w-0 flex-1">Add a passkey to sign in faster and safer</p>
      <Button asChild variant="secondary" size="sm">
        <a href="#passkey_name">Add one</a>
      </Button>
      <Button variant="ghost" size="sm" onClick={dismiss}>
        Dismiss
      </Button>
    </Alert>
  )
}
