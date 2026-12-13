import FeedCuratedClient from '@/components/feeds/FeedCuratedClient'
import FeedsHeader from '@/components/feeds/FeedsHeader'
import { PageContainer } from '@/components/ui/page-container'

export default function FeedsPage() {
  return (
    <PageContainer>
      <FeedsHeader />

      <FeedCuratedClient />
    </PageContainer>
  )
}
