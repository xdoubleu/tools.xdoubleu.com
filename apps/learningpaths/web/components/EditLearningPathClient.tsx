import { useRouter } from '@/hooks/navigation'
import { useLearningPath } from '../hooks/useLearningPaths'
import LearningPathForm from './LearningPathForm'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { LoadingState } from '@/components/ui/states'

type EditLearningPathClientProps = { id: string }

export default function EditLearningPathClient({ id }: EditLearningPathClientProps) {
  const { data, isLoading } = useLearningPath(id)
  const router = useRouter()
  const learningPath = data?.learningPath

  return (
    <PageContainer size="form">
      <PageHeader
        title="Edit learning path"
        breadcrumb={[
          { label: 'Learning paths', href: '/' },
          { label: learningPath?.title ?? 'Edit', href: `/${id}` },
          { label: 'Edit' }
        ]}
      />
      {isLoading && !learningPath && <LoadingState placement="page" />}
      {learningPath && (
        <LearningPathForm
          learningPath={learningPath}
          onSave={(savedId) => router.push(`/${savedId}`)}
          onCancel={() => router.push(`/${id}`)}
        />
      )}
    </PageContainer>
  )
}
