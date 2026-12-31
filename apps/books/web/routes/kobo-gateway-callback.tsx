import { useLoaderData, type HeadersArgs, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { books } from '../app'
import callbackScript from '../browser/koboGatewayCallback.tsx?worker&url'
import { allowing } from '../lib/contentSecurity'
import { KOBO_HELPER } from '../lib/kobo'
import { KOBO_GATEWAY_CALLBACK_ID } from '../lib/koboGateway'
import { finishGatewayKey } from '../lib/koboKey.server'

/** The callback hands the key to the helper on the Mac, never to the page. */
export const headers = ({ parentHeaders }: HeadersArgs) => {
  const headers = allowing(parentHeaders, { 'connect-src': [KOBO_HELPER] })
  headers.set('Cache-Control', 'no-store')
  return headers
}

/** Pocket ID sends the visitor back here with the answer for their Kobo Gateway key. */
export async function loader(visit: LoaderFunctionArgs) {
  const query = new URL(visit.request.url).searchParams
  const state = query.get('state') ?? ''
  const code = query.get('code') ?? ''
  if (!state || !code) return { token: '', error: 'That Kobo Gateway key could not be made.' }
  const made = await finishGatewayKey(visit, state, code)
  if (!made) return { token: '', error: 'That Kobo Gateway key could not be made.' }
  return { token: made.token, error: '' }
}

export default function KoboGatewayCallbackPage() {
  const { token, error } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={books} current="/settings">
      <title>Kobo Gateway updates</title>
      <PageHeader title="Kobo Gateway updates" />
      {error ? (
        <div className="space-y-4">
          <Alert tone="danger">{error}</Alert>
          <Button asChild variant="secondary">
            <a href="/settings">Back to settings</a>
          </Button>
        </div>
      ) : (
        <div id={KOBO_GATEWAY_CALLBACK_ID} data-token={token} className="space-y-2 text-sm">
          <noscript>Setting up Kobo Gateway updates needs JavaScript.</noscript>
          <script type="module" src={callbackScript} />
        </div>
      )}
    </AppFrame>
  )
}
