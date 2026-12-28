import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { ItemCard } from '@/components/ui/item-card'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { Cover } from '../components/Cover'
import { booksApi } from '../lib/api.server'
import { sourceLabel } from '../lib/sources'

/** The books that exactly the sites in the address know. */
export async function loader(visit: LoaderFunctionArgs) {
  const sources = new URL(visit.request.url).searchParams.getAll('source')
  // The API takes them in one, with commas.
  const params = { query: { sources: [sources.join(',')] } }
  const answer = await booksApi(visit).GET('/books/catalog/books', { params })
  return { sources, found: answered(visit, answer) }
}

export default function AdminBooksPage() {
  const { sources, found } = useLoaderData<typeof loader>()
  const title = `Only known by ${sources.map(sourceLabel).join(' and ')}`
  return (
    <AppFrame app={books} current="/settings">
      <title>{title}</title>
      <PageHeader
        breadcrumb={[{ label: 'Catalogue', href: '/admin' }, { label: 'Books' }]}
        title={title}
      />
      {found.length === 0 && <EmptyState>No books here.</EmptyState>}
      <CollectionGrid columns={2}>
        {found.map(({ id, title: name, authors, cover }) => (
          <ItemCard
            key={id}
            title={name}
            artwork={<Cover title={name} src={cover} size="sm" />}
            meta={authors.join(', ') || undefined}
          />
        ))}
      </CollectionGrid>
    </AppFrame>
  )
}
