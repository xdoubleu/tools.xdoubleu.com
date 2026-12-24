import { useRouteParams } from '@/hooks/navigation'
import EditRecipeClient from '../../../../components/recipes/EditRecipeClient'

type EditRecipeRouteParams = { id: string }

export default function EditRecipePage() {
  const { id } = useRouteParams<EditRecipeRouteParams>()

  return <EditRecipeClient id={id} />
}
