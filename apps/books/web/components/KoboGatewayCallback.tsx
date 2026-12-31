import { useEffect, useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { setGatewayKey } from '../lib/gatewayClient'

type Props = { token: string; leave?: (href: string) => void }

/** Gives the helper its Pocket ID key, to keep in the Keychain. */
export default function KoboGatewayCallback({
  token,
  leave = (href) => window.location.assign(href)
}: Props) {
  const [problem, setProblem] = useState('')

  useEffect(() => {
    let gone = false
    void (async () => {
      try {
        await setGatewayKey(token)
        if (!gone) leave('/settings?kobo=gateway-key')
      } catch (error) {
        if (!gone) setProblem(error instanceof Error ? error.message : 'That didn’t work.')
      }
    })()
    return () => {
      gone = true
    }
  }, [token, leave])

  if (problem) return <Alert tone="danger">The Kobo Gateway couldn’t keep the key: {problem}</Alert>
  return <p>Setting up Kobo Gateway updates…</p>
}
