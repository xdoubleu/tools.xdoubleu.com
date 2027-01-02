import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { BookGrid } from '../components/BookItem'
import { Problem } from '../components/Problem'
import { afterForm, loadLibrary } from '../lib/api.server'
import { changeBook } from '../lib/changes.server'
import { allBooks } from '../lib/library'
import { plural } from '../lib/volumes'

export async function loader(visit: LoaderFunctionArgs) {
  const { name = '' } = visit.params
  const all = allBooks(await loadLibrary(visit))
  return { name, own: all.filter(({ book }) => book.authors.includes(name)) }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  return afterForm(visit, form, await changeBook(visit, form))
}

export default function AuthorPage() {
  const { name, own } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  return (
    <AppFrame app={books} current="/library">
      <title>{name}</title>
      <PageHeader
        breadcrumb={[{ label: 'Library', href: '/library' }, { label: name }]}
        title={name}
        description={`${plural(own.length, 'book')} in your library`}
      />
      <Problem attempt={attempt} />
      {own.length > 0 ? <BookGrid books={own} /> : <EmptyState>No books here.</EmptyState>}
    </AppFrame>
  )
}
