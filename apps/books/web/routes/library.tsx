import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ChoiceLinks } from '@platform/components/ChoiceLinks'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { PageHeader, PageHeaderLink } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState, ErrorState } from '@/components/ui/states'
import { books } from '../app'
import { BookGrid } from '../components/BookItem'
import { BookTable } from '../components/BookTable'
import { ExternalList } from '../components/ExternalList'
import { LibraryFilters } from '../components/LibraryFilters'
import { PageLinks } from '../components/PageLinks'
import { Problem } from '../components/Problem'
import { SearchForm } from '../components/SearchForm'
import { SeriesCards } from '../components/SeriesCards'
import { afterForm, booksApi, loadLibrary, loadSeriesList } from '../lib/api.server'
import { changeBook, changeSeries } from '../lib/changes.server'
import {
  address,
  allBooks,
  onShelf,
  ownShelves,
  ownTags,
  readView,
  select,
  shelfChoices,
  viewHref
} from '../lib/library'
import { seriesSections } from '../lib/volumes'

const MOST = 200

export async function loader(visit: LoaderFunctionArgs) {
  const query = new URL(visit.request.url).searchParams
  const view = readView(query)
  const q = (query.get('q') ?? '').trim().slice(0, MOST)
  const library = await loadLibrary(visit)
  const shelves = ownShelves(library)
  if (q) {
    const api = booksApi(visit)
    const asked = { query: { q, page: view.page } }
    const found = answered(visit, await api.GET('/books/search', { params: asked }))
    // Nothing of their own: look for it at the sites that know books.
    const elsewhere =
      found.books.length === 0 && view.page === 1
        ? ((await api.GET('/books/external', { params: { query: { q } } })).data ?? null)
        : undefined
    return { kind: 'search' as const, q, page: view.page, shelves, ...found, elsewhere }
  }
  const all = allBooks(library)
  const choices = [
    { value: 'all', label: 'All' },
    ...shelfChoices(shelves),
    { value: 'favourite', label: 'Favourites' }
  ].map(({ value, label }) => ({
    href: viewHref({ ...view, shelf: value, page: 1 }),
    label,
    active: view.shelf === value,
    count: all.filter(onShelf(value)).length
  }))
  const tabs = [...choices, { href: '/library?shelf=series', label: 'Series', active: false }]
  if (view.shelf === 'series') {
    const sections = seriesSections(await loadSeriesList(visit), library)
    const last = tabs.length - 1
    return {
      kind: 'series' as const,
      sections,
      tabs: tabs.map((tab, i) => ({ ...tab, active: i === last }))
    }
  }
  return { kind: 'shelf' as const, view, tabs, tags: ownTags(library), ...select(all, view) }
}

/** Changes a book, or drops a series and takes it back. */
export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const problem = text(form, 'book')
    ? await changeBook(visit, form)
    : await changeSeries(visit, text(form, 'series'), text(form, 'intent'))
  return afterForm(visit, form, problem)
}

type Loaded = Awaited<ReturnType<typeof loader>>
type Search = { kind: 'search' }
type SearchPartProps = { found: Extract<Loaded, Search> }

function SearchPart({ found }: SearchPartProps) {
  const { q, page, books: own, more, elsewhere, shelves } = found
  return (
    <div className="space-y-4">
      {own.length > 0 ? (
        <BookGrid books={own} />
      ) : (
        <EmptyState placement="inline">{`Nothing in your library matches “${q}”.`}</EmptyState>
      )}
      <PageLinks
        page={page}
        more={more}
        hrefOf={(to) => address('/library', { q, page: String(to) })}
      />
      {elsewhere === null && <ErrorState what="results of other sites" />}
      {elsewhere && elsewhere.length > 0 && (
        <section className="space-y-3">
          <SectionHeading>Not in your library</SectionHeading>
          <ExternalList found={elsewhere} shelves={shelves} />
        </section>
      )}
      {!elsewhere?.length && (
        <a
          href={address('/add', { q })}
          className="inline-flex min-h-11 items-center font-medium underline"
        >
          Add another book
        </a>
      )}
    </div>
  )
}

type Shelf = { kind: 'shelf' }
type ShelfPartProps = { shelf: Extract<Loaded, Shelf> }

function ShelfPart({ shelf }: ShelfPartProps) {
  const { view, tags, shown, count, more } = shelf
  return (
    <div className="space-y-4">
      <LibraryFilters key={viewHref(view)} view={view} tags={tags} />
      <p className="text-sm text-muted">{`${count} ${count === 1 ? 'book' : 'books'}`}</p>
      {shown.length === 0 && <EmptyState>No books here.</EmptyState>}
      {shown.length > 0 &&
        (view.table ? <BookTable books={shown} view={view} /> : <BookGrid books={shown} />)}
      <PageLinks page={view.page} more={more} hrefOf={(page) => viewHref({ ...view, page })} />
    </div>
  )
}

export default function LibraryPage() {
  const loaded = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const query = loaded.kind === 'search' ? loaded.q : undefined
  return (
    <AppFrame app={books} current="/library">
      <title>Library</title>
      <PageHeader
        title="Library"
        actions={<PageHeaderLink href="/shelves">Shelves and tags</PageHeaderLink>}
      />
      <Problem attempt={attempt} />
      <SearchForm action="/library" label="Search books" query={query} />
      {loaded.kind !== 'search' && (
        <div className="mb-4">
          <ChoiceLinks aria-label="Shelves" choices={loaded.tabs} />
        </div>
      )}
      {loaded.kind === 'search' && <SearchPart found={loaded} />}
      {loaded.kind === 'series' && <SeriesCards sections={loaded.sections} />}
      {loaded.kind === 'shelf' && <ShelfPart shelf={loaded} />}
    </AppFrame>
  )
}
