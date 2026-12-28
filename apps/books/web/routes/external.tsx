import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DetailHeader } from '@/components/ui/detail-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import BookDescription from '../components/BookDescription'
import { Cover } from '../components/Cover'
import { AddForm } from '../components/ExternalList'
import { Problem } from '../components/Problem'
import { afterForm, booksApi, loadLibrary, loadSeriesList } from '../lib/api.server'
import { providerLabel } from '../lib/bookShelves'
import { changeSeries } from '../lib/changes.server'
import { ownShelves } from '../lib/library'
import { seriesHref, seriesLabel } from '../lib/volumes'

export async function loader(visit: LoaderFunctionArgs) {
  const { provider = '', id = '' } = visit.params
  const params = { path: { provider, id } }
  const [answer, library, listed] = await Promise.all([
    booksApi(visit).GET('/books/external/{provider}/{id}', { params }),
    loadLibrary(visit),
    loadSeriesList(visit)
  ])
  const book = answered(visit, answer)
  return {
    book,
    shelves: ownShelves(library),
    followed: listed.some(({ name }) => name === book.series?.name)
  }
}

/** Follows the book's series; adding the book itself is a form of the page to add one. */
export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  return afterForm(visit, form, await changeSeries(visit, text(form, 'series'), 'follow'))
}

export default function ExternalPage() {
  const { book, shelves, followed } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const { title, authors, coverUrl, provider, isbn13, series, description } = book
  return (
    <AppFrame app={books} current="/library">
      <title>{title}</title>
      <DetailHeader
        breadcrumb={[{ label: 'Library', href: '/library' }, { label: title }]}
        title={title}
        artwork={<Cover title={title} src={coverUrl} size="lg" />}
        meta={[authors.join(', '), isbn13 && `ISBN ${isbn13}`].filter(Boolean).join(' · ')}
        status={<Badge variant="secondary">{providerLabel(provider)}</Badge>}
      />
      <Problem attempt={attempt} />
      <div className="space-y-6">
        <div className="max-w-md">
          <AddForm book={book} shelves={shelves} />
        </div>
        {series && (
          <div className="flex flex-wrap items-center gap-3">
            <a
              href={seriesHref(series.name)}
              className="inline-flex min-h-11 items-center underline"
            >
              {seriesLabel(series)}
            </a>
            {!followed && (
              <KeepPlaceForm anchor="" fields={{ series: series.name }}>
                <Button type="submit" variant="secondary" size="sm">
                  Add series
                </Button>
              </KeepPlaceForm>
            )}
          </div>
        )}
        <section className="space-y-3">
          <SectionHeading>Description</SectionHeading>
          {description ? (
            <BookDescription description={description} />
          ) : (
            <EmptyState placement="inline">No description.</EmptyState>
          )}
        </section>
      </div>
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
