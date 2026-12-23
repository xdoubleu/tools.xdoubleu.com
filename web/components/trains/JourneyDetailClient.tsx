import { PageContainer } from '@/components/ui/page-container'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { ErrorState, LoadingState } from '@/components/ui/states'
import JourneyLegCard from '@/components/trains/JourneyLegCard'
import JourneyAlternativePanel from '@/components/trains/JourneyAlternativePanel'
import { useJourneyDetail } from '@/hooks/useTrains'
import { useJourneyLive } from '@/hooks/useJourneySocket'

type JourneyDetailClientProps = { journeyId: string }

export default function JourneyDetailClient({ journeyId }: JourneyDetailClientProps) {
  const { data, error, isLoading, mutate } = useJourneyDetail(journeyId)
  const { connected, pushedDetail } = useJourneyLive(journeyId, () => mutate())

  if (isLoading) return <LoadingState placement="page" label="journey" />
  if (error) return <ErrorState placement="page" what="journey" />

  // A websocket push is the latest rebuild and wins over the SWR fetch.
  const journey = pushedDetail ?? data?.journey
  if (!journey) return <ErrorState placement="page" what="journey" />

  return (
    <PageContainer size="narrow">
      <PageHeader
        title="Journey"
        breadcrumb={[{ label: 'Trains', href: '/trains' }, { label: 'Journey' }]}
        actions={
          <Button
            variant="secondary"
            size="sm"
            className="min-h-11"
            aria-label="Refresh live status"
            onClick={() => mutate()}
          >
            {connected ? 'Live' : 'Reconnecting…'}
          </Button>
        }
      />

      {journey.alternative && (
        <div className="mb-4">
          <JourneyAlternativePanel alternative={journey.alternative} />
        </div>
      )}

      <div className="space-y-3">
        {journey.legs.map((leg, i) => (
          <JourneyLegCard key={`${leg.tripShortName}-${i}`} leg={leg} />
        ))}
      </div>
    </PageContainer>
  )
}
