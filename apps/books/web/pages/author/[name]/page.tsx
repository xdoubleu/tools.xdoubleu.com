import { useRouteParams } from '@/hooks/navigation'
import AuthorBooksClient from '../../../components/AuthorBooksClient'

type AuthorRouteParams = { name: string }

export default function AuthorBooksPage() {
  const { name } = useRouteParams<AuthorRouteParams>()
  const decoded = decodeURIComponent(name)
  return <AuthorBooksClient name={decoded} />
}
