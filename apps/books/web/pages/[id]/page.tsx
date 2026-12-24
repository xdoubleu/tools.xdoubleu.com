import { useRouteParams } from '@/hooks/navigation'
import BookDetailClient from '../../components/BookDetailClient'

type BookRouteParams = { id: string }

export default function BookDetailPage() {
  const { id } = useRouteParams<BookRouteParams>()
  return <BookDetailClient id={id} />
}
