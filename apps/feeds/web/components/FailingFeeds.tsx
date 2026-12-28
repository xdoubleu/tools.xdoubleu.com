import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { SettingsSection } from '@/components/ui/settings-section'
import { EmptyState } from '@/components/ui/states'
import { pluralize } from '@/lib/format'
import type { Schemas } from '../lib/api.server'
import { nameOf } from '../lib/names'

type FailingFeedsProps = { feeds: Schemas['UnhealthyFeed'][] }

/** Everyone's feeds that fail, for an admin. */
export function FailingFeeds({ feeds }: FailingFeedsProps) {
  return (
    <SettingsSection title="Failing feeds" description="Of everyone; only admins see this.">
      {feeds.length === 0 && <EmptyState placement="inline">All feeds are healthy.</EmptyState>}
      <ul className="space-y-2">
        {feeds.map((feed, i) => (
          <li key={i}>
            <Card variant="inset" className="space-y-1 text-sm wrap-anywhere">
              <p className="font-medium">{nameOf(feed)}</p>
              {feed.url && <p className="text-muted">{feed.url}</p>}
              <Badge variant="danger">{pluralize(feed.failures, 'failure')}</Badge>
              <p className="text-muted">{feed.lastError}</p>
            </Card>
          </li>
        ))}
      </ul>
    </SettingsSection>
  )
}
