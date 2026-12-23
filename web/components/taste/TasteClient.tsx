import AppSections from '@/components/AppSections'
import ListSwitch from '@/components/ListSwitch'
import TasteEvents from '@/components/taste/TasteEvents'
import TasteProfile from '@/components/taste/TasteProfile'
import TasteRecommendations from '@/components/taste/TasteRecommendations'
import TasteShows from '@/components/taste/TasteShows'
import TasteStats from '@/components/taste/TasteStats'
import { useSharedList } from '@/hooks/useSharedList'
import { EmptyState } from '@/components/ui/states'
import { SectionCard } from '@/components/ui/section-card'

export type TasteSection = 'picks' | 'profile' | 'stats' | 'shows' | 'history'

type TasteClientProps = { section: TasteSection }

/** One taste subpage under the app's sections; shows are personal, so the family scope has none. */
export default function TasteClient({ section }: TasteClientProps) {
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
      {section === 'picks' && <TasteRecommendations />}
      {section === 'profile' && <TasteProfile />}
      {section === 'stats' && <TasteStats />}
      {section === 'shows' &&
        (shared ? (
          <EmptyState placement="inline">Favourite shows are personal: switch to Mine.</EmptyState>
        ) : (
          <TasteShows />
        ))}
      {section === 'history' && (
        <SectionCard title="Log">
          <TasteEvents />
        </SectionCard>
      )}
    </div>
  )
}
