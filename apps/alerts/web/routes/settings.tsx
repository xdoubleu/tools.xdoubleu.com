import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted, answered } from '@platform/lib/api.server'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { alerts } from '../app'
import { alertsApi } from '../lib/api.server'
import { text } from '../lib/forms'

const SAVE_ERROR = 'Could not save the Slack webhook. It must be an https:// address.'

const NOTICE: Record<string, string> = {
  slack: 'Slack webhook saved.',
  cleared: 'Slack webhook removed.'
}

export async function loader(visit: LoaderFunctionArgs) {
  const settings = answered(visit, await alertsApi(visit).GET('/alerts/settings'))
  const { origin, searchParams } = new URL(visit.request.url)
  return {
    ...settings,
    origin,
    notice: NOTICE[searchParams.get('saved') ?? ''] ?? ''
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const clearing = text(form, 'intent') === 'clear'
  const slackWebhookUrl = clearing ? '' : text(form, 'slackWebhookUrl')
  const answer = await alertsApi(visit).PUT('/alerts/settings', {
    body: { slackWebhookUrl }
  })
  if (answer.response.status === 422) {
    return data({ slackWebhookUrl, error: SAVE_ERROR }, 400)
  }
  accepted(visit, answer)
  return redirect(`/settings?saved=${slackWebhookUrl ? 'slack' : 'cleared'}`)
}

export default function SettingsPage() {
  const { slackConfigured, origin, notice } = useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()
  return (
    <AppFrame app={alerts} current="/settings">
      <title>Alerts settings</title>
      <PageHeader title="Settings" />
      {notice && !refused && (
        <Alert tone="success" className="mb-6">
          {notice}
        </Alert>
      )}
      <SettingsSections>
        <SettingsSection
          title="Slack"
          description="Where alerts are posted when a rule sends them to Slack."
          actions={
            <Badge variant={slackConfigured ? 'success' : 'secondary'}>
              {slackConfigured ? 'Configured' : 'Not configured'}
            </Badge>
          }
        >
          <form method="post" className="space-y-4">
            <Field
              label="Slack incoming webhook URL"
              htmlFor="slackWebhookUrl"
              hint="Stored encrypted and never shown again. Saving replaces the current webhook."
              error={refused?.error}
            >
              <Input
                id="slackWebhookUrl"
                name="slackWebhookUrl"
                type="url"
                placeholder="https://hooks.slack.com/services/…"
                defaultValue={refused?.slackWebhookUrl}
                autoComplete="off"
                aria-describedby={refused && 'slackWebhookUrl-error'}
                required
              />
            </Field>
            <Button type="submit" name="intent" value="save">
              {slackConfigured ? 'Replace webhook' : 'Save webhook'}
            </Button>
          </form>
          {slackConfigured && (
            <form method="post">
              <Button type="submit" name="intent" value="clear" variant="destructive">
                Remove webhook
              </Button>
            </form>
          )}
        </SettingsSection>
        <SettingsSection
          title="Ingest endpoints"
          description="Give these addresses and secrets to the senders that report alerts."
        >
          <Field
            label="Alertmanager"
            htmlFor="ingest-alertmanager"
            hint="Send with the bearer secret in the Authorization header."
          >
            <Input
              id="ingest-alertmanager"
              readOnly
              value={`${origin}/alerts/ingest/alertmanager`}
              className="font-mono"
            />
          </Field>
          <Field
            label="Sentry"
            htmlFor="ingest-sentry"
            hint="Signed with Sentry-Hook-Signature over the raw body."
          >
            <Input
              id="ingest-sentry"
              readOnly
              value={`${origin}/alerts/ingest/sentry`}
              className="font-mono"
            />
          </Field>
          <Field
            label="PostHog"
            htmlFor="ingest-posthog"
            hint="Send with the bearer secret in the Authorization header."
          >
            <Input
              id="ingest-posthog"
              readOnly
              value={`${origin}/alerts/ingest/posthog`}
              className="font-mono"
            />
          </Field>
        </SettingsSection>
      </SettingsSections>
    </AppFrame>
  )
}
