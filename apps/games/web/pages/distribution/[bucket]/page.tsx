import { useRouteParams } from '@/hooks/navigation'
import SteamDistributionClient from '../../../components/SteamDistributionClient'

type DistributionRouteParams = { bucket: string }

export default function Page() {
  const { bucket } = useRouteParams<DistributionRouteParams>()

  return <SteamDistributionClient bucket={bucket} />
}
