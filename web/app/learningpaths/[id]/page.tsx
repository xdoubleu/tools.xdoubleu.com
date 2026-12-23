import { useRouteParams } from '@/hooks/navigation'
import PathClient from './PathClient'

type PathRouteParams = { id: string }

export default function LearningPathPage() {
  const { id } = useRouteParams<PathRouteParams>()

  return <PathClient id={id} />
}
