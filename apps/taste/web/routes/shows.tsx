import { Podcast } from 'lucide-react'
import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted, answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Artwork } from '@/components/ui/artwork'
import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { Input } from '@/components/ui/input'
import { ItemCard } from '@/components/ui/item-card'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { pluralize } from '@/lib/format'
import { tasteOn } from '../app'
import { tasteApi, type Schemas } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const search = new URL(visit.request.url).searchParams.get('q')?.trim() ?? ''
  const all = answered(visit, await tasteApi(visit).GET('/shows'))
  const wanted = search.toLowerCase()
  const shows = all.filter(({ title, author }) =>
    [title, author].some((name) => name.toLowerCase().includes(wanted))
  )
  return { shows, search, any: all.length > 0, total: all.length }
}

export async function action(visit: ActionFunctionArgs) {
  const id = text(await visit.request.formData(), 'id')
  const params = { path: { id } }
  accepted(visit, await tasteApi(visit).DELETE('/shows/{id}', { params }))
  const { pathname, search } = new URL(visit.request.url)
  return redirect(pathname + search)
}

type ShowCardProps = { show: Schemas['Show'] }

function ShowCard({ show: { id, title, author, artworkUrl } }: ShowCardProps) {
  return (
    <ItemCard
      title={title}
      artwork={<Artwork src={artworkUrl} title={title} size="square" />}
      meta={author || undefined}
      actions={
        <details>
          <summary
            aria-label={`Remove ${title}…`}
            className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium text-danger"
          >
            Remove…
          </summary>
          <form method="post" className="space-y-2">
            <Input type="hidden" name="id" value={id} readOnly />
            <p className="text-sm text-muted">
              It leaves your favourites. You can add it again from search.
            </p>
            <Button type="submit" variant="destructive">
              Remove
            </Button>
          </form>
        </details>
      }
    />
  )
}

export default function ShowsPage() {
  const { shows, search, any, total } = useLoaderData<typeof loader>()
  const counted = search
    ? `${shows.length} of ${pluralize(total, 'show')}`
    : pluralize(total, 'show')
  const description = `${counted} count as podcasts you like. They are only yours, not your family’s.`
  const add = (
    <Button asChild>
      <a href="/shows/add">Add a show</a>
    </Button>
  )
  return (
    <AppFrame app={tasteOn(false)} current="/shows">
      <title>Favourite shows</title>
      <PageHeader title="Shows" description={description} actions={add} />
      {!any && <EmptyState icon={Podcast}>No favourite shows yet.</EmptyState>}
      {any && (
        <form action="/shows" role="search" className="mb-6 flex gap-2">
          <Input
            type="search"
            name="q"
            aria-label="Search shows"
            placeholder="Search shows"
            defaultValue={search}
          />
          <Button type="submit" variant="secondary">
            Search
          </Button>
        </form>
      )}
      {any && shows.length === 0 && <EmptyState>No shows match.</EmptyState>}
      <CollectionGrid columns={2}>
        {shows.map((show) => (
          <ShowCard key={show.id} show={show} />
        ))}
      </CollectionGrid>
    </AppFrame>
  )
}
