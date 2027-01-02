import type { LoaderFunctionArgs } from 'react-router'
import { appMetaFor, manifestFor } from '../lib/appMeta'

/** The installable web app manifest of the app this server serves. */
export function loader({ request }: LoaderFunctionArgs) {
  const manifest = manifestFor(appMetaFor(request))
  return new Response(JSON.stringify(manifest), {
    headers: {
      'Content-Type': 'application/manifest+json',
      'Cache-Control': 'no-cache'
    }
  })
}
