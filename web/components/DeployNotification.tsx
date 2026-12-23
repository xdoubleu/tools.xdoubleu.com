import { useRef, useState } from 'react'
import useSWR from 'swr'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { RemoveButton } from '@/components/ui/remove-button'
import { swrKeys } from '@/lib/swrKeys'
import { getRelease } from '@/lib/env'

const POLL_INTERVAL_MS = 60_000

type ReleaseResponse = { release: string }

async function fetchRelease(url: string): Promise<ReleaseResponse> {
  const res = await fetch(url)
  return res.json()
}

export default function DeployNotification() {
  const baseline = useRef(getRelease())
  const [dismissed, setDismissed] = useState(false)
  const { data } = useSWR(swrKeys.webRelease, fetchRelease, {
    refreshInterval: POLL_INTERVAL_MS
  })

  // ponytail: 'dev' is the local baseline, never a real deploy.
  const newVersionAvailable =
    !dismissed && baseline.current !== 'dev' && !!data?.release && data.release !== baseline.current

  if (!newVersionAvailable) return null

  return (
    <div className="fixed right-4 bottom-[calc(var(--tab-bar-height)+1rem+env(safe-area-inset-bottom))] lg:bottom-[calc(1rem+env(safe-area-inset-bottom))] z-50 max-w-xs">
      <Card className="flex items-center gap-3">
        <p className="flex-1 text-sm text-fg">A new version is available.</p>
        <Button size="sm" onClick={() => window.location.reload()}>
          Reload
        </Button>
        <RemoveButton aria-label="Dismiss" onClick={() => setDismissed(true)} />
      </Card>
    </div>
  )
}
