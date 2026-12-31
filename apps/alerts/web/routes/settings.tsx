import type { LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { alerts } from '../app'
import { alertsApi } from '../lib/api.server'

/** The page is open to the same people as the API. */
export async function loader(visit: LoaderFunctionArgs) {
  answered(visit, await alertsApi(visit).GET('/rules'))
  return null
}

export default function SettingsPage() {
  return (
    <AppFrame app={alerts} current="/settings">
      <title>Alerts settings</title>
      <PageHeader title="Settings" />
      <SettingsSections>
        <SettingsSection
          title="Ingest endpoints"
          description="Alertmanager, Sentry and PostHog need a personal ingest key from Pocket ID. Create one to get the three addresses to give them."
        >
          <form method="post" action="/settings/ingest/connect">
            <Button type="submit">Create ingest key</Button>
          </form>
        </SettingsSection>
      </SettingsSections>
    </AppFrame>
  )
}
