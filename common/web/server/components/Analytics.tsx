import { useRouteLoaderData } from 'react-router'
import posthog from 'posthog-js/dist/array.full.no-external.js?url'
import { type loader } from '../app/root'

/**
 * Records how a page is used, in PostHog. Only the menu's frame has it, so a page for
 * guests never does.
 */
export function Analytics() {
  const analytics = useRouteLoaderData<typeof loader>('root')?.analytics
  if (!analytics) return null
  return (
    <>
      <script defer src={posthog} />
      <script
        defer
        src="/analytics.js"
        data-key={analytics.key}
        data-host={analytics.host}
        data-user={analytics.userId}
      />
    </>
  )
}
