import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { PageHeader } from '@/components/ui/page-header'
import { games } from '../app'
import { gamesApi } from '../lib/api.server'

const connections = 'https://connections.xdoubleu.com'

export async function loader(visit: LoaderFunctionArgs) {
  const settings = answered(visit, await gamesApi(visit).GET('/games/settings'))
  return { connected: settings.connected }
}

export default function SettingsPage() {
  const { connected } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={games} current="/settings">
      <title>Games settings</title>
      <PageHeader title="Settings" />
      <p>
        {connected
          ? 'Your Steam account is connected.'
          : 'No Steam account is connected.'}{' '}
        <a href={connections} className="underline">
          Manage Steam in Connections
        </a>
        .
      </p>
    </AppFrame>
  )
}
