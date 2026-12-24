import { useRouteParams } from '@/hooks/navigation'
import ExternalBookDetailClient from '../../../../components/ExternalBookDetailClient'

type ExternalBookRouteParams = { provider: string; providerId: string }

export default function ExternalBookDetailPage() {
  const { provider, providerId } = useRouteParams<ExternalBookRouteParams>()

  return <ExternalBookDetailClient provider={provider} providerId={providerId} />
}
