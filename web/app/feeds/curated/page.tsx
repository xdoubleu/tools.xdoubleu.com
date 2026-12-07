import AppSections from '@/components/AppSections'
import FeedCuratedClient from '@/components/feeds/FeedCuratedClient'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

export default function FeedCuratedPage() {
  return (
    <PageContainer>
      <PageHeader title="Curated feed" />
      <AppSections app="feeds" />

      <FeedCuratedClient />
    </PageContainer>
  )
}
