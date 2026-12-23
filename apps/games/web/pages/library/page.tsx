import AppSections from '@/components/AppSections'
import GamesLibrary from '../../components/GamesLibrary'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

export default function BacklogGamesLibraryPage() {
  return (
    <PageContainer size="wide">
      <PageHeader title="Games library" />
      <AppSections app="games" />

      <GamesLibrary />
    </PageContainer>
  )
}
