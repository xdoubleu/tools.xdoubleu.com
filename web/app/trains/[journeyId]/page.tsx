import { useRouteParams } from '@/hooks/navigation'
import JourneyDetailClient from '@/components/trains/JourneyDetailClient'

type JourneyRouteParams = { journeyId: string }

export default function JourneyDetailPage() {
  const { journeyId } = useRouteParams<JourneyRouteParams>()

  return <JourneyDetailClient journeyId={journeyId} />
}
