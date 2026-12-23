import { useRouteParams } from '@/hooks/navigation'
import MealPlanClient from './MealPlanClient'

type MealPlanRouteParams = { id: string }

export default function MealPlanPage() {
  const { id } = useRouteParams<MealPlanRouteParams>()

  return <MealPlanClient id={id} />
}
