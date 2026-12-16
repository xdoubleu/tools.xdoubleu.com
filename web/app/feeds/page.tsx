import FeedCuratedClient from '@/components/feeds/FeedCuratedClient'
import FeedSuggestionsNudge from '@/components/feeds/FeedSuggestionsNudge'
import FeedsHeader from '@/components/feeds/FeedsHeader'
import { PageContainer } from '@/components/ui/page-container'

export default function FeedsPage() {
  return (
    <PageContainer>
      <FeedsHeader />

      <FeedSuggestionsNudge />
      <FeedCuratedClient />
    </PageContainer>
  )
}
