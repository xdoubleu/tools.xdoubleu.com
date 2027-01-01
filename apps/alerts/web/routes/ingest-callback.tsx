import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { CopyButton } from '@platform/components/CopyButton'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { alerts } from '../app'
import { finishIngestKey } from '../lib/ingestKey.server'

const FAILED = 'That ingest key could not be made.'

/** Pocket ID sends the visitor back here with the answer for their ingest key. */
export async function loader(visit: LoaderFunctionArgs) {
  const query = new URL(visit.request.url).searchParams
  const state = query.get('state') ?? ''
  const code = query.get('code') ?? ''
  if (!state || !code) return { urls: undefined, error: FAILED }
  const made = await finishIngestKey(visit, state, code)
  if (!made) return { urls: undefined, error: FAILED }
  const origin = new URL(visit.request.url)
  // TLS ends at the proxy, so the server itself is asked over http.
  if (process.env.NODE_ENV === 'production') origin.protocol = 'https:'
  const base = `${origin.origin}/ingest/${encodeURIComponent(made.token)}`
  return {
    urls: {
      alertmanager: `${base}/alertmanager`,
      sentry: `${base}/sentry`,
      posthog: `${base}/posthog`
    },
    error: ''
  }
}

export default function IngestCallbackPage() {
  const { urls, error } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={alerts} current="/settings">
      <title>Ingest key</title>
      <PageHeader title="Ingest key" />
      {error ? (
        <div className="space-y-4">
          <Alert tone="danger">{error}</Alert>
          <Button asChild variant="secondary">
            <a href="/settings">Back to settings</a>
          </Button>
        </div>
      ) : (
        urls && (
          <div className="max-w-xl space-y-4">
            <Alert tone="warn">
              This key is shown once and is not stored here. Pocket ID owns it; to revoke it, delete
              the ingest key in Pocket ID or remove the person from the alerts group.
            </Alert>
            <Field
              label="Alertmanager"
              htmlFor="ingest-alertmanager"
              hint="Send this as the webhook URL. It needs no bearer secret."
            >
              <div className="flex flex-wrap gap-2">
                <Input
                  id="ingest-alertmanager"
                  className="ph-no-capture min-w-0 flex-1 font-mono"
                  value={urls.alertmanager}
                  readOnly
                />
                <CopyButton target="ingest-alertmanager" />
              </div>
            </Field>
            <Field label="Sentry" htmlFor="ingest-sentry" hint="Use this as the webhook URL.">
              <div className="flex flex-wrap gap-2">
                <Input
                  id="ingest-sentry"
                  className="ph-no-capture min-w-0 flex-1 font-mono"
                  value={urls.sentry}
                  readOnly
                />
                <CopyButton target="ingest-sentry" />
              </div>
            </Field>
            <Field label="PostHog" htmlFor="ingest-posthog" hint="Use this as the webhook URL.">
              <div className="flex flex-wrap gap-2">
                <Input
                  id="ingest-posthog"
                  className="ph-no-capture min-w-0 flex-1 font-mono"
                  value={urls.posthog}
                  readOnly
                />
                <CopyButton target="ingest-posthog" />
              </div>
            </Field>
            <Button asChild variant="secondary">
              <a href="/settings">Back to settings</a>
            </Button>
          </div>
        )
      )}
    </AppFrame>
  )
}
