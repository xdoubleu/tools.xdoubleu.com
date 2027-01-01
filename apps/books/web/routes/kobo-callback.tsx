import { useLoaderData, type HeadersArgs, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { books } from '../app'
import ConnectKoboCallback from '../components/ConnectKoboCallback'
import { allowing } from '../lib/contentSecurity'
import { KOBO_CALLBACK_ID, KOBO_HELPER } from '../lib/kobo'
import { finishKoboKey } from '../lib/koboKey.server'

/** The helper on the Mac changes the plugged-in Kobo; the key comes from Pocket ID. */
export const headers = ({ parentHeaders }: HeadersArgs) =>
  allowing(parentHeaders, { 'connect-src': [KOBO_HELPER] })

/** Pocket ID sends the visitor back here with the answer for their Kobo key. */
export async function loader(visit: LoaderFunctionArgs) {
  const query = new URL(visit.request.url).searchParams
  const state = query.get('state') ?? ''
  const code = query.get('code') ?? ''
  if (!state || !code) return { url: '', serial: '', error: 'That Kobo could not be connected.' }
  const made = await finishKoboKey(visit, state, code)
  if (!made) return { url: '', serial: '', error: 'That Kobo could not be connected.' }
  const url = new URL(made.path, visit.request.url)
  // TLS ends at the proxy, so the server itself is asked over http.
  if (process.env.NODE_ENV === 'production') url.protocol = 'https:'
  return { url: url.href, serial: made.serial, error: '' }
}

export default function KoboCallbackPage() {
  const { url, serial, error } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={books} current="/settings">
      <title>Connect your Kobo</title>
      <PageHeader title="Connect your Kobo" />
      {error ? (
        <div className="space-y-4">
          <Alert tone="danger">{error}</Alert>
          <Button asChild variant="secondary">
            <a href="/settings">Back to settings</a>
          </Button>
        </div>
      ) : (
        <div
          id={KOBO_CALLBACK_ID}
          data-sync-url={url}
          data-serial={serial}
          className="space-y-2 text-sm"
        >
          <noscript>Connecting a Kobo needs JavaScript.</noscript>
          <ConnectKoboCallback syncUrl={url} serial={serial} />
        </div>
      )}
    </AppFrame>
  )
}
