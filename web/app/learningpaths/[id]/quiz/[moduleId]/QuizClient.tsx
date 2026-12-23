import { useLearningPath, useRecordItemProgress } from '@/hooks/useLearningPaths'
import ModuleQuiz from '@/components/learningpaths/ModuleQuiz'
import { Card } from '@/components/ui/card'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { moduleQuiz } from '@/lib/learningpaths/quiz'

type QuizClientProps = { id: string; moduleId: string }

export default function QuizClient({ id, moduleId }: QuizClientProps) {
  const { data, error, isLoading, mutate } = useLearningPath(id)
  const recordItemProgress = useRecordItemProgress()

  const learningPath = data?.learningPath
  const quizModule = learningPath?.modules.find((m) => m.id === moduleId)
  const pathHref = `/learningpaths/${id}`

  const completeCheckpoint = async (itemId: string) => {
    await recordItemProgress({ itemId, completed: true })
    await mutate()
  }

  return (
    <PageContainer size="form">
      <PageHeader
        title={quizModule ? `Quiz: ${quizModule.title}` : 'Quiz'}
        breadcrumb={[
          { label: 'Learning paths', href: '/learningpaths/list' },
          { label: learningPath?.title ?? 'Learning path', href: pathHref },
          { label: 'Quiz' }
        ]}
      />

      {isLoading && !learningPath && <LoadingState placement="page" label="quiz" />}
      {error && !learningPath && <ErrorState placement="page" what="quiz" />}
      {learningPath && (!quizModule || !moduleQuiz(quizModule)) && (
        <EmptyState placement="page">This module has no quiz.</EmptyState>
      )}
      {quizModule && moduleQuiz(quizModule) && (
        <Card variant="inset">
          <ModuleQuiz module={quizModule} onPassed={completeCheckpoint} />
        </Card>
      )}
    </PageContainer>
  )
}
