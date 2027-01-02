import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { CopyButton } from '@platform/components/CopyButton'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { todos } from '../app'
import { finishWebhook } from '../lib/webhooks.server'

/** Pocket ID sends the visitor back here with the answer for their webhook key. */
export async function loader(visit: LoaderFunctionArgs) {
  const query = new URL(visit.request.url).searchParams
  const state = query.get('state') ?? ''
  const code = query.get('code') ?? ''
  if (!state || !code) return { url: '', projectId: '', error: 'That webhook could not be made.' }
  const made = await finishWebhook(visit, state, code)
  if (!made) return { url: '', projectId: '', error: 'That webhook could not be made.' }
  const url = new URL(made.path, visit.request.url)
  // TLS ends at the proxy, so the server itself is asked over http.
  if (process.env.NODE_ENV === 'production') url.protocol = 'https:'
  return { url: url.href, projectId: made.projectId, error: '' }
}

export default function HooksCallbackPage() {
  const { url, projectId, error } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={todos} current="/lists">
      <title>Webhook</title>
      <PageHeader title="Webhook" />
      {error ? (
        <div className="space-y-4">
          <Alert tone="danger">{error}</Alert>
          <Button asChild variant="secondary">
            <a href="/lists">Back to lists</a>
          </Button>
        </div>
      ) : (
        <div className="max-w-md space-y-4">
          <Field label="Send deliveries to this address" htmlFor="webhook-url">
            {/* Whoever has the link can post as the person, so it is never recorded. */}
            <div className="flex flex-wrap gap-2">
              <Input
                id="webhook-url"
                className="ph-no-capture min-w-0 flex-1"
                value={url}
                readOnly
              />
              <CopyButton target="webhook-url" />
            </div>
          </Field>
          <p className="text-sm text-muted">
            The token in this address is held by Pocket ID and is shown only once. To withdraw all
            your webhook keys, remove the Todos hooks app in Pocket ID.
          </p>
          <Button asChild variant="secondary">
            <a href={`/project/${projectId}/settings`}>Back to project settings</a>
          </Button>
        </div>
      )}
    </AppFrame>
  )
}
