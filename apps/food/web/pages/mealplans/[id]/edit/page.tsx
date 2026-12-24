import { useRouteParams } from '@/hooks/navigation'
import EditPlanClient from '../../../../components/mealplans/EditPlanClient'

type EditPlanRouteParams = { id: string }

export default function EditPlanPage() {
  const { id } = useRouteParams<EditPlanRouteParams>()

  return <EditPlanClient id={id} />
}
