import { useRouteParams } from '@/hooks/navigation'
import PathClient from '../../components/PathClient'

type PathRouteParams = { id: string }

export default function LearningPathPage() {
  const { id } = useRouteParams<PathRouteParams>()

  return <PathClient id={id} />
}
