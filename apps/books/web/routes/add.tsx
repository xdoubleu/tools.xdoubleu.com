import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { text } from '@platform/lib/forms'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState, ErrorState } from '@/components/ui/states'
import { books } from '../app'
import { ExternalList } from '../components/ExternalList'
import { ManualForm } from '../components/ManualForm'
import { Problem } from '../components/Problem'
import { SearchForm } from '../components/SearchForm'
import { Unfold } from '../components/Unfold'
import { booksApi, loadLibrary } from '../lib/api.server'
import { addBook } from '../lib/changes.server'
import { address, ownShelves } from '../lib/library'

export async function loader(visit: LoaderFunctionArgs) {
  const q = (new URL(visit.request.url).searchParams.get('q') ?? '').trim().slice(0, 200)
  const shelves = ownShelves(await loadLibrary(visit))
  if (!q) return { q, shelves, found: [] }
  const params = { query: { q } }
  const { data: found = null } = await booksApi(visit).GET('/books/external', { params })
  return { q, shelves, found }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const problem = await addBook(visit, form)
  if (problem) return data({ error: problem }, 422)
  return redirect(address('/library', { q: text(form, 'title').slice(0, 200) }))
}

export default function AddPage() {
  const { q, shelves, found } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  return (
    <AppFrame app={books} current="/add">
      <title>Add a book</title>
      <PageHeader title="Add a book" />
      <Problem attempt={attempt} />
      <SearchForm action="/add" label="Title, author or ISBN" query={q} autoFocus={!q} />
      <div className="space-y-6">
        {!found && <ErrorState what="search results" />}
        {q && found?.length === 0 && <EmptyState>{`No books match “${q}”.`}</EmptyState>}
        {found && <ExternalList found={found} shelves={shelves} />}
        <Unfold
          title="Type it in yourself"
          open={attempt !== undefined || (q !== '' && found?.length === 0)}
        >
          <ManualForm shelves={shelves} />
        </Unfold>
      </div>
    </AppFrame>
  )
}
