import { useEffect, useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { configureGateway, probeGateway } from '../lib/gatewayClient'

type Props = { syncUrl: string; serial?: string; leave?: (href: string) => void }

/** Uses the helper on the Mac to make the plugged-in Kobo sync with us. */
export default function ConnectKoboCallback({
  syncUrl,
  serial,
  leave = (href) => window.location.assign(href)
}: Props) {
  const [problem, setProblem] = useState('')

  useEffect(() => {
    let gone = false
    void (async () => {
      try {
        const helper = await probeGateway()
        if (gone) return
        if (!helper) {
          setProblem('Start the Kobo Gateway on this Mac, then try again.')
          return
        }
        const kobo =
          helper.kobos.find((one) => one.serial === serial) ??
          (helper.kobos.length > 0 ? helper.kobos[0] : undefined)
        if (!kobo) {
          setProblem('Plug in your Kobo with a USB cable, then try again.')
          return
        }
        await configureGateway(syncUrl, kobo.volumePath)
        if (!gone) leave('/settings?kobo=connected')
      } catch (error) {
        if (!gone) setProblem(error instanceof Error ? error.message : 'That didn’t work.')
      }
    })()
    return () => {
      gone = true
    }
  }, [syncUrl, serial, leave])

  if (problem) return <Alert tone="danger">{problem}</Alert>
  return <p>Connecting your Kobo…</p>
}
