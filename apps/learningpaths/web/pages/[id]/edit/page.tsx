import { useRouteParams } from '@/hooks/navigation'
import EditLearningPathClient from '../../../components/EditLearningPathClient'

type EditPathRouteParams = { id: string }

export default function EditLearningPathPage() {
  const { id } = useRouteParams<EditPathRouteParams>()

  return <EditLearningPathClient id={id} />
}
