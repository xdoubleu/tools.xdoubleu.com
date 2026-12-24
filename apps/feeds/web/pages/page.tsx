import FeedCuratedClient from '../components/FeedCuratedClient'
import FeedSuggestionsNudge from '../components/FeedSuggestionsNudge'
import FeedsHeader from '../components/FeedsHeader'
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
