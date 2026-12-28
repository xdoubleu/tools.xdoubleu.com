import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { Problem } from '../components/Problem'
import { SourceCards } from '../components/SourceCards'
import { booksApi, loadBook, problemWith } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const { entry } = await loadBook(visit, visit.params.id)
  const { book } = entry
  const asked = new URL(visit.request.url).searchParams
  const query = {
    title: asked.get('title')?.trim() || undefined,
    author: asked.get('author')?.trim() || undefined
  }
  const params = { path: { id: book.id }, query }
  const answer = await booksApi(visit).GET('/books/catalog/books/{id}/sources', { params })
  return {
    id: entry.id,
    title: book.title,
    asked: { title: query.title ?? book.title, author: query.author ?? book.authors.join(', ') },
    proposal: answered(visit, answer)
  }
}

/** Takes over what a site says about the book. */
export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const { entry } = await loadBook(visit, visit.params.id)
  const params = { path: { id: entry.book.id } }
  const body = {
    source: text(form, 'source'),
    index: Number(text(form, 'index')),
    title: text(form, 'title'),
    author: text(form, 'author')
  }
  const answer = await booksApi(visit).POST('/books/catalog/books/{id}/sources', { params, body })
  const problem = problemWith(visit, answer)
  return problem ? data({ error: problem }, 422) : redirect(`/${entry.id}`)
}

export default function SourcesPage() {
  const { id, title, asked, proposal } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  return (
    <AppFrame app={books} current="/library">
      <title>{`${title}: other sites`}</title>
      <PageHeader
        breadcrumb={[{ label: title, href: `/${id}` }, { label: 'Other sites' }]}
        title="What other sites say"
      />
      <Problem attempt={attempt} />
      <form className="mb-6 flex flex-wrap items-end gap-2">
        <Field label="Title" htmlFor="title" className="min-w-0 flex-1 basis-48">
          <Input id="title" name="title" defaultValue={asked.title} maxLength={1000} />
        </Field>
        <Field label="Author" htmlFor="author" className="min-w-0 flex-1 basis-48">
          <Input id="author" name="author" defaultValue={asked.author} maxLength={1000} />
        </Field>
        <Button type="submit" variant="secondary">
          Search
        </Button>
      </form>
      {proposal.sources.length === 0 && (
        <EmptyState placement="inline">No other site knows this book by these words.</EmptyState>
      )}
      <SourceCards
        proposal={proposal}
        apply={({ source, index }) => (
          <form method="post">
            {Object.entries({ source, index, ...asked }).map(([name, value]) => (
              <Input key={name} type="hidden" name={name} value={value} readOnly />
            ))}
            <Button type="submit" variant="secondary">
              Use this
            </Button>
          </form>
        )}
      />
    </AppFrame>
  )
}
