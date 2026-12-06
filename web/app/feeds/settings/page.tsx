import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSections } from '@/components/ui/settings-section'
import FeedDailyEmailCard from '@/components/feeds/FeedDailyEmailCard'
import FeedFilterRulesCard from '@/components/feeds/FeedFilterRulesCard'
import FeedsNotificationSettingsCard from '@/components/feeds/FeedsNotificationSettingsCard'

export default function FeedsSettingsPage() {
  return (
    <PageContainer size="narrow">
      <PageHeader
        title="Feed settings"
        breadcrumb={[{ label: 'Feeds', href: '/feeds' }, { label: 'Settings' }]}
      />

      <SettingsSections>
        <FeedFilterRulesCard />
        <FeedDailyEmailCard />
        <FeedsNotificationSettingsCard />
      </SettingsSections>
    </PageContainer>
  )
}
