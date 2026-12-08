import AppSections from '@/components/AppSections'
import FeedReaderClient from '@/components/feeds/FeedReaderClient'
import FeedsHeader from '@/components/feeds/FeedsHeader'
import FeedRuleSuggestionsCard from '@/components/feeds/FeedRuleSuggestionsCard'
import FeedDropSuggestionsCard from '@/components/feeds/FeedDropSuggestionsCard'
import { PageContainer } from '@/components/ui/page-container'

export default function FeedsPage() {
  return (
    <PageContainer>
      <FeedsHeader />
      <AppSections app="feeds" />

      <FeedRuleSuggestionsCard className="mb-6" />
      <FeedDropSuggestionsCard className="mb-6" />

      <FeedReaderClient />
    </PageContainer>
  )
}
