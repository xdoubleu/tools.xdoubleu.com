import { useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { Checkbox } from '@/components/ui/checkbox'
import { LoadingState } from '@/components/ui/states'
import type { GetNotificationSettingsResponse } from '@/lib/gen/observability/v1/observability_pb'
import { useAsyncAction } from '@/hooks/useAsyncAction'
import { useUpdateNotificationSettings } from '@/hooks/useNotificationSettings'

const SOURCE_LABELS: Record<string, string> = {
  sentry_issues: 'Sentry issues',
  failing_dependency_prs: 'Failing dependency PRs',
  unhealthy_feeds: 'Unhealthy feeds',
  security_alerts: 'Security alerts',
  open_feed_items: 'Open feed items'
}

const SOURCE_DESCRIPTIONS: Record<string, string> = {
  sentry_issues: 'Includes unresolved Sentry issues in the weekly digest email.',
  failing_dependency_prs:
    'Includes failing dependency (Renovate) pull requests in the weekly digest email.',
  unhealthy_feeds: 'Includes feeds failing to poll in the weekly digest email.',
  security_alerts:
    'Includes open Dependabot, code-scanning, and secret-scanning alerts in the weekly digest email.',
  open_feed_items: 'Includes feeds with unread items in the weekly digest email.'
}

function sourceLabel(sourceKey: string): string {
  return SOURCE_LABELS[sourceKey] ?? sourceKey
}

function sourceDescription(sourceKey: string): string {
  return SOURCE_DESCRIPTIONS[sourceKey] ?? ''
}

type NotificationToggleListProps = {
  data?: GetNotificationSettingsResponse
  sourceKeys: string[]
}

// One checkbox per allowlisted source_key; each page passes its own list so
// new sources don't leak onto the wrong page.
export default function NotificationToggleList({ data, sourceKeys }: NotificationToggleListProps) {
  const updateNotificationSettings = useUpdateNotificationSettings()
  const [pendingKey, setPendingKey] = useState<string | null>(null)
  const { run, error } = useAsyncAction()

  async function handleToggle(sourceKey: string, enabled: boolean) {
    setPendingKey(sourceKey)
    await run(
      () => updateNotificationSettings(sourceKey, enabled),
      `Couldn't save the ${sourceLabel(sourceKey)} setting. Try again.`
    )
    setPendingKey(null)
  }

  if (!data) {
    return <LoadingState placement="inline" />
  }

  const settings = data.settings.filter((s) => sourceKeys.includes(s.sourceKey))

  return (
    <>
      {error && (
        <Alert tone="danger" className="mb-3">
          {error}
        </Alert>
      )}
      <ul className="space-y-3">
        {settings.map((setting) => (
          <li key={setting.sourceKey} className="flex items-start justify-between gap-3">
            <div>
              <p className="text-sm font-medium text-fg">{sourceLabel(setting.sourceKey)}</p>
              <p className="text-xs text-muted">{sourceDescription(setting.sourceKey)}</p>
            </div>
            <Checkbox
              checked={setting.enabled}
              disabled={pendingKey === setting.sourceKey}
              onChange={(e) => handleToggle(setting.sourceKey, e.target.checked)}
              label={
                <span className="sr-only">
                  Email notifications for {sourceLabel(setting.sourceKey)}
                </span>
              }
            />
          </li>
        ))}
      </ul>
    </>
  )
}
