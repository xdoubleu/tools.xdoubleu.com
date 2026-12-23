import { useRouteParams } from '@/hooks/navigation'
import MovieTitleClient from '../../components/MovieTitleClient'

type MovieRouteParams = { id: string }

export default function MovieTitlePage() {
  const { id } = useRouteParams<MovieRouteParams>()

  return <MovieTitleClient id={id} />
}
