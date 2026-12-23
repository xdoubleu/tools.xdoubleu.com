import { useRouteParams } from '@/hooks/navigation'
import RecipeClient from '../../components/RecipeClient'

type RecipeRouteParams = { id: string }

export default function RecipePage() {
  const { id } = useRouteParams<RecipeRouteParams>()

  return <RecipeClient id={id} />
}
