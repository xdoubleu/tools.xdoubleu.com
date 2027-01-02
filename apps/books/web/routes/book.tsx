import {
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { accepted } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { Button } from '@/components/ui/button'
import { DetailHeader, type DetailHeaderProps } from '@/components/ui/detail-header'
import { PageHeaderLink } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import BookDescription from '../components/BookDescription'
import { BookFacts } from '../components/BookFacts'
import { ContinueHint, CopyForm } from '../components/CopyForm'
import { Cover } from '../components/Cover'
import { OwnedForms } from '../components/OwnedForms'
import { Problem } from '../components/Problem'
import { ProgressForm } from '../components/ProgressForm'
import { RatingForm } from '../components/RatingForm'
import { ReadDates } from '../components/ReadDates'
import { ReadLinks } from '../components/ReadLinks'
import { ShelfForm } from '../components/ShelfForm'
import { TagsForm } from '../components/TagsForm'
import { Volumes } from '../components/Volumes'
import { afterForm, booksApi, isAdmin, loadBook, loadSeriesList } from '../lib/api.server'
import { changeBook, changeSeries } from '../lib/changes.server'
import { ownShelves, ownTags, type Book } from '../lib/library'
import { readerFormats } from '../lib/readerSettings'
import { isLone, seriesHref, seriesLabel } from '../lib/volumes'

/** The other volumes of a book's series, and whether the series is followed. */
async function seriesOf(visit: LoaderFunctionArgs, { book }: Book) {
  if (!book.series) return undefined
  const params = { path: { name: book.series.name } }
  const [{ data: whole }, followed] = await Promise.all([
    booksApi(visit).GET('/books/series/{name}', { params }),
    loadSeriesList(visit)
  ])
  return {
    name: book.series.name,
    label: seriesLabel(book.series),
    lone: whole !== undefined && isLone(whole),
    followed: followed.some(({ name }) => name === book.series?.name),
    others: whole?.volumes.filter((volume) => volume.book?.book.id !== book.id) ?? []
  }
}

export async function loader(visit: LoaderFunctionArgs) {
  const { library, entry } = await loadBook(visit, visit.params.id)
  const api = booksApi(visit)
  const params = { path: { id: entry.book.id } }
  const printed = entry.tags.includes('own-physical')
  const readable = readerFormats(entry.formats).length > 0
  const [series, admin, copy, reading, kepub] = await Promise.all([
    seriesOf(visit, entry),
    isAdmin(visit),
    printed ? api.GET('/books/library/{id}/copy', { params }) : undefined,
    printed ? api.GET('/books/library/{id}/reading', { params }) : undefined,
    readable ? api.GET('/books/library/{id}/kepub', { params }) : undefined
  ])
  return {
    entry,
    series,
    admin,
    shelves: ownShelves(library),
    tags: ownTags(library),
    copy: copy?.data,
    reading: reading?.data?.reading,
    kepub: kepub?.data,
    today: todayIn(visitorTimeZone(visit.request))
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  if (text(form, 'intent') === 'delete') {
    const params = { path: { id: text(form, 'book') } }
    accepted(visit, await booksApi(visit).DELETE('/books/library/{id}', { params }))
    return redirect('/library')
  }
  const series = text(form, 'series')
  const problem = series
    ? await changeSeries(visit, series, text(form, 'intent'))
    : await changeBook(visit, form)
  return afterForm(visit, form, problem)
}

type Loaded = Awaited<ReturnType<typeof loader>>
type SeriesPartProps = { series: NonNullable<Loaded['series']>; shelves: string[] }

function SeriesPart({ series, shelves }: SeriesPartProps) {
  const { name, label, followed, others } = series
  return (
    <section id="series" className="scroll-mt-4 space-y-3">
      <SectionHeading>Series</SectionHeading>
      <div className="flex flex-wrap items-center gap-3">
        <a href={seriesHref(name)} className="inline-flex min-h-11 items-center underline">
          {label}
        </a>
        {!followed && (
          <KeepPlaceForm anchor="series" fields={{ intent: 'follow', series: name }}>
            <Button type="submit" variant="secondary" size="sm">
              Add series
            </Button>
          </KeepPlaceForm>
        )}
      </div>
      {others.length > 0 && <Volumes volumes={others} shelves={shelves} />}
    </section>
  )
}

type AuthorsProps = { names: string[] }

const Authors = ({ names }: AuthorsProps) =>
  names.map((name, i) => (
    <span key={name}>
      {i > 0 && ', '}
      <a
        href={`/author/${encodeURIComponent(name)}`}
        className="inline-flex min-h-11 items-center underline sm:min-h-0"
      >
        {name}
      </a>
    </span>
  ))

type Trail = DetailHeaderProps['breadcrumb']

function trailOf(book: Book['book'], series: Loaded['series']): Trail {
  const trail: Trail = [{ label: 'Library', href: '/library' }]
  const author = book.authors[0]
  if (author) trail.push({ label: author, href: `/author/${encodeURIComponent(author)}` })
  if (series && !series.lone) trail.push({ label: series.name, href: seriesHref(series.name) })
  trail.push({ label: book.title })
  return trail
}

export default function BookPage() {
  const loaded = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const { entry, series, admin, shelves, tags, copy, reading, kepub, today } = loaded
  const { id, book, status } = entry
  return (
    <AppFrame app={books} current="/library">
      <title>{book.title}</title>
      <DetailHeader
        breadcrumb={trailOf(book, series)}
        title={book.title}
        artwork={<Cover title={book.title} src={book.cover} size="lg" />}
        meta={book.authors.length > 0 ? <Authors names={book.authors} /> : undefined}
        status={<ShelfForm entry={entry} shelves={shelves} />}
        actions={admin && <PageHeaderLink href={`/${id}/edit`}>Edit</PageHeaderLink>}
      />
      <Problem attempt={attempt} />
      <div className="space-y-6">
        <ReadLinks entry={entry} />
        {status === 'currently-reading' && (
          <section id="progress" className="scroll-mt-4 space-y-3">
            <SectionHeading>Progress</SectionHeading>
            <ProgressForm entry={entry} anchor="progress" />
            <ContinueHint reading={reading} book={book.id} />
          </section>
        )}
        {copy?.syncable && <CopyForm copy={copy} book={book.id} />}
        {status === 'read' && <RatingForm entry={entry} />}
        <ReadDates entry={entry} today={today} />
        <OwnedForms entry={entry} kepub={kepub} />
        <TagsForm entry={entry} known={tags} />
        {series && !series.lone && <SeriesPart series={series} shelves={shelves} />}
        <section className="space-y-3">
          <SectionHeading>Description</SectionHeading>
          {book.description ? (
            <BookDescription description={book.description} />
          ) : (
            <EmptyState placement="inline">No description.</EmptyState>
          )}
        </section>
        <BookFacts entry={entry} />
        <ConfirmDelete
          what="from library"
          note="Your shelf, rating, dates and tags for this book go too."
          fields={{ book: book.id }}
        />
      </div>
    </AppFrame>
  )
}
