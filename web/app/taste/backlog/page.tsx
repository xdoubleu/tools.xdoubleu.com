import TasteBacklogClient from '@/components/taste/TasteBacklogClient'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

export default function TasteBacklogPage() {
  return (
    <PageContainer>
      <PageHeader
        title="Backlog triage"
        description="What to read, watch and play next, and what to let go."
      />
      <TasteBacklogClient />
    </PageContainer>
  )
}
