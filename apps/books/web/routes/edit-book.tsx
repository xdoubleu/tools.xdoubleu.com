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
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader, PageHeaderLink } from '@/components/ui/page-header'
import { Textarea } from '@/components/ui/textarea'
import { books } from '../app'
import { Problem } from '../components/Problem'
import { booksApi, isAdmin, loadBook, problemWith, refuse } from '../lib/api.server'
import { seriesIn } from '../lib/changes.server'

export async function loader(visit: LoaderFunctionArgs) {
  const [{ entry }, admin] = await Promise.all([loadBook(visit, visit.params.id), isAdmin(visit)])
  return admin ? { id: entry.id, book: entry.book } : refuse(403)
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const { entry } = await loadBook(visit, visit.params.id)
  const params = { path: { id: entry.book.id } }
  const authors = text(form, 'authors').split(',')
  const body = {
    title: text(form, 'title'),
    authors: authors.map((author) => author.trim()).filter(Boolean),
    isbn13: text(form, 'isbn13'),
    description: text(form, 'description'),
    pageCount: Number(text(form, 'pages')) || undefined,
    coverUrl: text(form, 'cover-url'),
    series: seriesIn(form)
  }
  const answer = await booksApi(visit).PUT('/books/catalog/books/{id}', { params, body })
  const problem = problemWith(visit, answer)
  return problem ? data({ error: problem }, 422) : redirect(`/${entry.id}`)
}

export default function EditBookPage() {
  const { id, book } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const { title, authors, isbn13, pageCount, series, description } = book
  return (
    <AppFrame app={books} current="/library">
      <title>{`Edit ${title}`}</title>
      <PageHeader
        breadcrumb={[{ label: title, href: `/${id}` }, { label: 'Edit' }]}
        title="Edit book"
        description="Everyone who has this book sees these."
        actions={<PageHeaderLink href={`/${id}/sources`}>Ask other sites</PageHeaderLink>}
      />
      <Problem attempt={attempt} />
      <form method="post" className="space-y-4">
        <Field label="Title" htmlFor="title">
          <Input id="title" name="title" defaultValue={title} maxLength={1000} required />
        </Field>
        <Field label="Authors" htmlFor="authors" hint="With a comma between them.">
          <Input id="authors" name="authors" defaultValue={authors.join(', ')} />
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="ISBN-13" htmlFor="isbn13">
            <Input id="isbn13" name="isbn13" inputMode="numeric" defaultValue={isbn13} />
          </Field>
          <Field label="Pages" htmlFor="pages">
            <Input
              id="pages"
              name="pages"
              type="number"
              inputMode="numeric"
              min={0}
              defaultValue={pageCount}
            />
          </Field>
        </div>
        <Field
          label="Address of another cover"
          htmlFor="cover-url"
          hint="Leave it empty to keep the cover."
        >
          <Input id="cover-url" name="cover-url" type="url" />
        </Field>
        <Field label="Series" htmlFor="series">
          <Input id="series" name="series" defaultValue={series?.name} />
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Number in the series" htmlFor="position">
            <Input
              id="position"
              name="position"
              type="number"
              inputMode="decimal"
              step="any"
              min={0}
              defaultValue={series?.position}
            />
          </Field>
          <Field label="Through number" htmlFor="position-end" hint="For more volumes in one.">
            <Input
              id="position-end"
              name="position-end"
              type="number"
              inputMode="decimal"
              step="any"
              min={0}
              defaultValue={series?.positionEnd}
            />
          </Field>
        </div>
        <Field label="Description" htmlFor="description">
          <Textarea id="description" name="description" rows={8} defaultValue={description} />
        </Field>
        <Button type="submit">Save</Button>
      </form>
    </AppFrame>
  )
}
