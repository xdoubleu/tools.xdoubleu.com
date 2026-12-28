import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { text } from '@platform/lib/forms'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { Problem } from '../components/Problem'
import { StatusSelect } from '../components/StatusSelect'
import { Unfold } from '../components/Unfold'
import { afterForm, booksApi, loadLibrary, problemWith, refuse } from '../lib/api.server'
import { allBooks, onShelf, ownShelves, ownTags } from '../lib/library'
import { plural } from '../lib/volumes'

export async function loader(visit: LoaderFunctionArgs) {
  const library = await loadLibrary(visit)
  const all = allBooks(library)
  return {
    shelves: ownShelves(library).map((name) => ({ name, count: all.filter(onShelf(name)).length })),
    tags: ownTags(library).map((name) => ({
      name,
      count: all.filter(({ tags }) => tags.includes(name)).length
    }))
  }
}

async function change(visit: ActionFunctionArgs, form: FormData) {
  const api = booksApi(visit)
  const body = { name: text(form, 'new-name') }
  const path = { name: text(form, 'name') }
  const intent = text(form, 'intent')
  if (!intent.startsWith('delete') && !body.name) return 'Type a name first.'
  switch (intent) {
    case 'create':
      return problemWith(visit, await api.POST('/books/shelves', { body }))
    case 'rename-shelf':
      return problemWith(visit, await api.PUT('/books/shelves/{name}', { params: { path }, body }))
    case 'delete-shelf': {
      const params = { path, query: { target: text(form, 'target') } }
      return problemWith(visit, await api.DELETE('/books/shelves/{name}', { params }))
    }
    case 'rename-tag':
      return problemWith(visit, await api.PUT('/books/tags/{name}', { params: { path }, body }))
    case 'delete-tag':
      return problemWith(visit, await api.DELETE('/books/tags/{name}', { params: { path } }))
    default:
      return refuse()
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  return afterForm(visit, form, await change(visit, form))
}

type RenameProps = { kind: 'shelf' | 'tag'; name: string }

const Rename = ({ kind, name }: RenameProps) => (
  <form method="post" className="flex gap-2">
    <Input type="hidden" name="name" value={name} readOnly />
    <Input
      name="new-name"
      aria-label={`New name for ${name}`}
      defaultValue={name}
      maxLength={200}
      required
    />
    <Button type="submit" name="intent" value={`rename-${kind}`} variant="secondary">
      Rename
    </Button>
  </form>
)

type ShelfCardProps = { name: string; count: number; others: string[] }

const ShelfCard = ({ name, count, others }: ShelfCardProps) => (
  <Card>
    <Unfold title={`${name} · ${plural(count, 'book')}`}>
      <Rename kind="shelf" name={name} />
      <form method="post" className="flex flex-wrap items-end gap-2">
        <Input type="hidden" name="name" value={name} readOnly />
        <Field label="Move its books to" htmlFor={`target-${name}`} className="min-w-0 flex-1">
          <StatusSelect shelves={others} id={`target-${name}`} name="target" />
        </Field>
        <Button type="submit" name="intent" value="delete-shelf" variant="destructive">
          Delete shelf
        </Button>
      </form>
    </Unfold>
  </Card>
)

type TagCardProps = { name: string; count: number }

const TagCard = ({ name, count }: TagCardProps) => (
  <Card>
    <Unfold title={`${name} · ${plural(count, 'book')}`}>
      <Rename kind="tag" name={name} />
      <form method="post" className="flex flex-wrap items-center gap-2">
        <Input type="hidden" name="name" value={name} readOnly />
        <Button type="submit" name="intent" value="delete-tag" variant="destructive">
          Delete tag
        </Button>
        <span className="text-sm text-muted">The books stay.</span>
      </form>
    </Unfold>
  </Card>
)

export default function ShelvesPage() {
  const { shelves, tags } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const names = shelves.map(({ name }) => name)
  return (
    <AppFrame app={books} current="/library">
      <title>Shelves and tags</title>
      <PageHeader
        breadcrumb={[{ label: 'Library', href: '/library' }, { label: 'Shelves and tags' }]}
        title="Shelves and tags"
      />
      <Problem attempt={attempt} />
      <section className="mb-8 space-y-3">
        <SectionHeading>Your shelves</SectionHeading>
        <form method="post" className="flex gap-2">
          <Input
            name="new-name"
            aria-label="Name of the new shelf"
            placeholder="New shelf…"
            maxLength={200}
            required
          />
          <Button type="submit" name="intent" value="create" variant="secondary">
            Create
          </Button>
        </form>
        {shelves.length === 0 && (
          <EmptyState placement="inline">No shelves of your own yet.</EmptyState>
        )}
        {shelves.map(({ name, count }) => (
          <ShelfCard
            key={name}
            name={name}
            count={count}
            others={names.filter((other) => other !== name)}
          />
        ))}
      </section>
      <section className="space-y-3">
        <SectionHeading>Tags</SectionHeading>
        {tags.length === 0 && (
          <EmptyState placement="inline">No tags yet. Add one on a book’s page.</EmptyState>
        )}
        {tags.map(({ name, count }) => (
          <TagCard key={name} name={name} count={count} />
        ))}
      </section>
    </AppFrame>
  )
}
