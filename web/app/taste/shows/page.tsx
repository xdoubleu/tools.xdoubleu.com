import TasteClient from '@/components/taste/TasteClient'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

export default function TasteShowsPage() {
  return (
    <PageContainer>
      <PageHeader title="Favourite shows" />
      <TasteClient section="shows" />
    </PageContainer>
  )
}
