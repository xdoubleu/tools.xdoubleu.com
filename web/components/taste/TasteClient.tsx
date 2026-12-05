import AppSections from '@/components/AppSections'
import ListSwitch from '@/components/ListSwitch'
import TasteEvents from '@/components/taste/TasteEvents'
import TasteProfile from '@/components/taste/TasteProfile'
import TasteRecommendations from '@/components/taste/TasteRecommendations'
import TasteShows from '@/components/taste/TasteShows'
import TasteStats from '@/components/taste/TasteStats'
import { useSharedList } from '@/hooks/useSharedList'
import { SectionCard } from '@/components/ui/section-card'

/** The profile, then picks with the shows that steer them, then stats above the log. */
export default function TasteClient() {
  const shared = useSharedList()
  return (
    <div className="space-y-6">
      <AppSections app="taste" />
      <ListSwitch />
      {shared && (
        <p className="text-sm text-muted">
          The family&apos;s shared movies &amp; series list, read as one person. Your own taste
          stays separate.
        </p>
      )}
      <TasteProfile />
      <div className="flex flex-col gap-6 lg:flex-row lg:items-start">
        <div className="min-w-0 flex-1">
          <TasteRecommendations />
        </div>
        {!shared && (
          <div className="min-w-0 lg:w-96 lg:shrink-0">
            <TasteShows columns={1} />
          </div>
        )}
      </div>
      <TasteStats />
      <SectionCard title="Log">
        <TasteEvents />
      </SectionCard>
    </div>
  )
}
