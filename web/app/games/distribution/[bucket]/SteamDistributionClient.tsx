import { useSearchParams, useRouter } from '@/hooks/navigation'
import { useSteamDistribution, type SteamMode } from '@/hooks/useGames'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { GameCard } from '@/components/games/GameCards'

const MODES = ['all', 'solo', 'co-op'] as const

const isMode = (value: string | null): value is SteamMode => MODES.some((m) => m === value)

type SteamDistributionClientProps = { bucket: string }

export default function SteamDistributionClient({ bucket }: SteamDistributionClientProps) {
  const bucketNum = Number(bucket)
  const searchParams = useSearchParams()
  const router = useRouter()
  const modeParam = searchParams.get('mode')
  const mode: SteamMode = isMode(modeParam) ? modeParam : 'all'
  const setMode = (value: SteamMode) => {
    const params = new URLSearchParams(searchParams)
    if (value === 'all') params.delete('mode')
    else params.set('mode', value)
    router.replace(`/games/distribution/${bucket}${params.size ? `?${params}` : ''}`)
  }

  const { data, error, isLoading } = useSteamDistribution(bucketNum, mode)

  const label = data?.data?.label ?? `${bucket}% range`
  const games = data?.data?.games ?? []
  const libraryHref = mode === 'all' ? '/games/library' : `/games/library?mode=${mode}`
  const modeQuery = mode === 'all' ? '' : `&mode=${mode}`

  return (
    <PageContainer>
      <PageHeader title={label} breadcrumb={[{ label: 'Games', href: libraryHref }, { label }]} />

      <div className="mb-4">
        <SegmentedTabs
          aria-label="Play mode"
          value={mode}
          onChange={setMode}
          options={[
            { value: 'all', label: 'All' },
            { value: 'solo', label: 'Solo' },
            { value: 'co-op', label: 'Co-op' }
          ]}
        />
      </div>

      {isLoading && <LoadingState placement="page" />}
      {error && <ErrorState placement="page" what="distribution" />}

      {!isLoading && (
        <>
          {games.length === 0 && <EmptyState placement="page">No games in this range.</EmptyState>}
          {games.length > 0 && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              {games.map((g) => (
                <GameCard
                  key={g.id}
                  game={g}
                  href={`/games/${g.id}?bucket=${bucketNum}&label=${encodeURIComponent(label)}${modeQuery}`}
                  showFavourite
                />
              ))}
            </div>
          )}
        </>
      )}
    </PageContainer>
  )
}
