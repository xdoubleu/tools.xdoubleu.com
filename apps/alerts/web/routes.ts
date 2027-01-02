import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('alerts', '/', 'rules.tsx'),
  appRoute('alerts', '/hooks', 'hooks.tsx'),
  appRoute('alerts', '/deliveries', 'deliveries.tsx'),
  appRoute('alerts', '/settings', 'settings.tsx'),
  appRoute('alerts', '/settings/ingest/connect', 'ingest-connect.ts'),
  appRoute('alerts', '/settings/ingest/callback', 'ingest-callback.tsx'),
  appRoute('alerts', '/ingest/alertmanager', 'ingest-alertmanager.ts'),
  appRoute('alerts', '/ingest/sentry', 'ingest-sentry.ts'),
  appRoute('alerts', '/ingest/posthog', 'ingest-posthog.ts')
]
