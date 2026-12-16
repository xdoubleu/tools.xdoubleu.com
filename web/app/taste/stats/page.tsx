import TasteClient from '@/components/taste/TasteClient'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

export default function TasteStatsPage() {
  return (
    <PageContainer>
      <PageHeader title="Taste stats" />
      <TasteClient section="stats" />
    </PageContainer>
  )
}
