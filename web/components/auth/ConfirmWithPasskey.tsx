import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { getApiUrl } from '@/lib/env'

interface ConfirmWithPasskeyProps {
  /** The local path to come back to. */
  next: string
}

/** Sends someone to Pocket ID to prove it's them, for an action the api refused without it. */
export function ConfirmWithPasskey({ next }: ConfirmWithPasskeyProps) {
  const href = `${getApiUrl()}/auth/pocket-id/start?confirm=1&next=${encodeURIComponent(next)}`
  return (
    <Alert tone="warn">
      <p>
        First confirm it&apos;s you with your passkey. You come back to this page and have 5 minutes
        to do this.
      </p>
      <Button asChild variant="secondary" size="sm">
        <a href={href}>Confirm with passkey</a>
      </Button>
    </Alert>
  )
}
