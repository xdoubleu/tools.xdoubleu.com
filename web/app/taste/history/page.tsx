import TasteClient from '@/components/taste/TasteClient'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

export default function TasteHistoryPage() {
  return (
    <PageContainer>
      <PageHeader title="Taste history" />
      <TasteClient section="history" />
    </PageContainer>
  )
}
