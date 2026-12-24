import { useRouteParams } from '@/hooks/navigation'
import QuizClient from '../../../../components/QuizClient'

type QuizRouteParams = { id: string; moduleId: string }

export default function ModuleQuizPage() {
  const { id, moduleId } = useRouteParams<QuizRouteParams>()

  return <QuizClient id={id} moduleId={moduleId} />
}
