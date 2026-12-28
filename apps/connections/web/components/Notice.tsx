import { Alert } from '@/components/ui/alert'
import { Link } from '@/components/ui/link'
import { siteOf } from '../lib/sites'

type NoticeProps = { connected: string | null; failed: string | null; left: string | null }

/** How the last change went. */
export function Notice({ connected, failed, left }: NoticeProps) {
  const site = siteOf(connected ?? failed ?? left)
  if (!site) return null
  if (connected) return <Alert tone="success">{`${site.name} is connected.`}</Alert>
  if (failed) {
    return <Alert tone="danger">{`${site.name} could not be connected. Try again.`}</Alert>
  }
  return (
    <Alert tone="warn">
      {`${site.name} is disconnected here, and no app can use it any more. ${site.name} itself may still have the permission: `}
      <Link href={site.manage} className="underline">{`remove it at ${site.name}`}</Link>.
    </Alert>
  )
}
