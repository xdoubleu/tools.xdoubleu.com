import { useEffect, useRef, useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { restoreKobo } from '../lib/connectKobo'
import {
  probeGateway,
  REQUIRED_GATEWAY_VERSION,
  updateGateway,
  type GatewayKobo,
  type GatewayStatus
} from '../lib/gatewayClient'
import { HELPER_DOWNLOAD, syncsWithUs } from '../lib/kobo'
import { defaultDeviceName } from '../lib/koboDevice'

const LOOK_EVERY_MS = 2000

/** The helper on this Mac, looked for all the time; undefined until the first look. */
function useHelper() {
  const [helper, setHelper] = useState<GatewayStatus | null>()
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>
    let gone = false
    const look = async () => {
      const found = await probeGateway()
      if (gone) return
      setHelper(found)
      timer = setTimeout(() => void look(), LOOK_EVERY_MS)
    }
    void look()
    return () => {
      gone = true
      clearTimeout(timer)
    }
  }, [])
  return helper
}

function GetHelper() {
  return (
    <div className="space-y-2 text-sm">
      <p>
        To connect a Kobo you need a Mac with Apple Silicon and the Kobo helper, a small app in the
        menu bar. Start it if you have it already.
      </p>
      <Button asChild variant="secondary">
        <a href={HELPER_DOWNLOAD}>Download the Kobo helper</a>
      </Button>
      <p className="text-muted">
        Drag it into Applications and open it. macOS blocks it the first time: go to System Settings
        → Privacy &amp; Security and choose Open Anyway.
      </p>
    </div>
  )
}

type KoboProps = { kobo: GatewayKobo; busy: boolean; change: (work: Work) => void }
type Work = { run: () => Promise<void>; done: string }

function PluggedIn({ kobo, busy, change }: KoboProps) {
  const name = defaultDeviceName(kobo.serial)
  const ours = syncsWithUs(kobo.currentEndpoint, window.location.origin)
  if (!ours) {
    return (
      <form
        method="post"
        action="/kobo/connect"
        className="flex flex-wrap items-center justify-between gap-2"
      >
        <p className="text-sm">{name} is plugged in.</p>
        <Input type="hidden" name="serial" value={kobo.serial} readOnly />
        <Input type="hidden" name="name" value={defaultDeviceName(kobo.serial)} readOnly />
        <Button type="submit">Connect</Button>
      </form>
    )
  }
  const work = { run: () => restoreKobo(kobo), done: 'restored' }
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="text-sm">{name} syncs with Books.</p>
      <Button type="button" variant="secondary" disabled={busy} onClick={() => change(work)}>
        Back to only the Kobo store
      </Button>
    </div>
  )
}

type ConnectKoboProps = { leave?: (href: string) => void }

/** Connects the Kobo that is plugged in, through the helper on this Mac. */
export default function ConnectKobo({
  leave = (href) => window.location.assign(href)
}: ConnectKoboProps) {
  const helper = useHelper()
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')
  const asked = useRef(false)
  const old = helper ? helper.version < REQUIRED_GATEWAY_VERSION : false

  useEffect(() => {
    if (!old || asked.current) return
    asked.current = true
    updateGateway().catch(() =>
      setProblem('The Kobo helper couldn’t update itself. Download it again.')
    )
  }, [old])

  const change = async ({ run, done }: Work) => {
    setBusy(true)
    setProblem('')
    try {
      await run()
      leave(`/settings?kobo=${done}`)
    } catch (error) {
      setProblem(error instanceof Error ? error.message : 'That didn’t work.')
      setBusy(false)
    }
  }

  if (helper === undefined) return <p className="text-sm text-muted">Looking for a Kobo…</p>
  return (
    <div className="space-y-3">
      {problem && <Alert tone="danger">{problem}</Alert>}
      {!helper && <GetHelper />}
      {old && <p className="text-sm text-muted">Updating the Kobo helper…</p>}
      {helper && !old && helper.kobos.length === 0 && (
        <p className="text-sm text-muted">Plug in your Kobo with a USB cable to connect it.</p>
      )}
      {!old &&
        helper?.kobos.map((kobo) => (
          <PluggedIn
            key={kobo.volumePath}
            kobo={kobo}
            busy={busy}
            change={(work) => void change(work)}
          />
        ))}
    </div>
  )
}
