import { Button } from '@/components/ui/button'
import { ConnectionRow } from '@/components/ui/connection-row'
import { Input } from '@/components/ui/input'
import { showDate } from '@platform/lib/times'
import type { Connection } from '../lib/api.server'
import { siteOf } from '../lib/sites'

type ActionProps = { site: string; name: string; connected: boolean }

function Action({ site, name, connected }: ActionProps) {
  return (
    <form method="post">
      <Input type="hidden" name="site" value={site} readOnly />
      <Button
        type="submit"
        name="intent"
        value={connected ? 'disconnect' : 'connect'}
        variant={connected ? 'secondary' : 'default'}
        aria-label={`${connected ? 'Disconnect' : 'Connect'} ${name}`}
      >
        {connected ? 'Disconnect' : 'Connect'}
      </Button>
    </form>
  )
}

type SiteRowProps = { connection: Connection; timeZone: string }

/** One service, what it is for, and the button that goes with its state. */
export function SiteRow({ connection, timeZone }: SiteRowProps) {
  const { site: id, setUp, connectedAt } = connection
  const site = siteOf(id)
  if (!site) return null
  const state = connectedAt ? `Connected on ${showDate(connectedAt, timeZone)}.` : ''
  const missing = setUp ? '' : 'It has not been set up yet.'
  return (
    <ConnectionRow
      name={site.name}
      connected={connectedAt !== undefined}
      detail={[site.use, state, missing].filter(Boolean).join(' ')}
      actions={setUp && <Action site={id} name={site.name} connected={connectedAt !== undefined} />}
    />
  )
}
