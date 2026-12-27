import { useState } from 'react'
import { Code, ConnectError } from '@connectrpc/connect'
import { ConfirmWithPasskey } from '@/components/auth/ConfirmWithPasskey'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { SettingsSection } from '@/components/ui/settings-section'
import { useRouter } from '@/hooks/navigation'
import { useSignOut } from '@/hooks/useAuth'
import { useBeginPocketIdLink, usePocketIdLink, useUnlinkPocketId } from '@/hooks/usePocketId'

const REAUTH_HREF = `/auth/sign-in?next=${encodeURIComponent('/settings')}`

const FAILURES: Record<string, string> = {
  taken: 'That Pocket ID account, or yours here, is already linked. Unlink it first.',
  failed: 'Linking didn’t work. Try again.'
}

/** Links the signed-in person's account to their Pocket ID account, or removes the link. */
export function PocketIdSection() {
  const { data, error: loadError, mutate } = usePocketIdLink()
  const beginLink = useBeginPocketIdLink()
  const unlink = useUnlinkPocketId()
  const signOut = useSignOut()
  const router = useRouter()

  const result = new URLSearchParams(window.location.search).get('pocket_id') ?? ''
  const [error, setError] = useState(FAILURES[result] ?? '')
  const [busy, setBusy] = useState(false)
  const [needsReauth, setNeedsReauth] = useState(false)

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true)
    setError('')
    setNeedsReauth(false)
    try {
      await action()
    } catch (err) {
      if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
        setNeedsReauth(true)
      } else {
        setError(err instanceof ConnectError ? err.rawMessage : 'Something went wrong. Try again.')
      }
    } finally {
      setBusy(false)
    }
  }

  const link = () =>
    run(async () => {
      window.location.href = await beginLink()
    })

  const remove = () =>
    run(async () => {
      await unlink()
      await mutate()
    })

  const reauthenticate = async () => {
    await signOut()
    router.replace(REAUTH_HREF)
  }

  return (
    <SettingsSection
      title="Pocket ID"
      description="One sign-in for all apps. Your current sign-in keeps working."
    >
      {error && <Alert tone="danger">{error}</Alert>}
      {loadError && <Alert tone="danger">Could not load your Pocket ID link.</Alert>}
      {needsReauth && data?.linked && <ConfirmWithPasskey next="/settings" />}
      {needsReauth && !data?.linked && (
        <Alert tone="warn">
          <p>For safety, this needs a sign-in within the last 5 minutes.</p>
          <Button variant="secondary" size="sm" onClick={() => void reauthenticate()}>
            Sign in again
          </Button>
        </Alert>
      )}
      {data?.linked && (
        <>
          <p className="text-sm">
            Linked to <strong>{data.username}</strong>.
          </p>
          <Button variant="secondary" disabled={busy} onClick={() => void remove()}>
            Unlink
          </Button>
        </>
      )}
      {data && !data.linked && (
        <Button disabled={busy} onClick={() => void link()}>
          Link Pocket ID
        </Button>
      )}
    </SettingsSection>
  )
}
