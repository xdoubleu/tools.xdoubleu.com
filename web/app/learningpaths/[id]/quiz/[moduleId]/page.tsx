import { useRouteParams } from '@/hooks/navigation'
import QuizClient from './QuizClient'

type QuizRouteParams = { id: string; moduleId: string }

export default function ModuleQuizPage() {
  const { id, moduleId } = useRouteParams<QuizRouteParams>()

  return <QuizClient id={id} moduleId={moduleId} />
}
