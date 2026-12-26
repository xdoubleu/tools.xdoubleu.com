import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { getApiUrl } from '@/lib/env'

const MESSAGES: Record<string, string> = {
  unknown:
    'This Pocket ID account isn’t linked yet. Sign in the way you’re used to, then link it in Settings.',
  failed: 'Signing in with Pocket ID didn’t work. Try again.'
}

interface PocketIdSignInProps {
  /** The local path to open after signing in. */
  next: string
}

/** Sends the browser to Pocket ID and shows what went wrong when it comes back. */
export function PocketIdSignIn({ next }: PocketIdSignInProps) {
  const result = new URLSearchParams(window.location.search).get('pocket_id') ?? ''
  const message = MESSAGES[result]
  return (
    <div className="mb-4 space-y-4">
      {message && <Alert tone="danger">{message}</Alert>}
      <Button asChild className="w-full">
        <a href={`${getApiUrl()}/auth/pocket-id/start?next=${encodeURIComponent(next)}`}>
          Continue with Pocket ID
        </a>
      </Button>
    </div>
  )
}
