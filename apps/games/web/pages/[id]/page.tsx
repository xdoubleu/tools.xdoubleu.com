import { useRouteParams } from '@/hooks/navigation'
import SteamGameClient from '../../components/SteamGameClient'

type SteamGameRouteParams = { id: string }

export default function SteamGamePage() {
  const { id } = useRouteParams<SteamGameRouteParams>()

  return <SteamGameClient id={id} />
}
