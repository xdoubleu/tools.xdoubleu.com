import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { safeArticle } from '@platform/lib/article.server'
import { Button } from '@/components/ui/button'
import { DetailHeader } from '@/components/ui/detail-header'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { booksApi, loadBook } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const { entry } = await loadBook(visit, visit.params.id)
  const { id, title, authors, sourceUrl } = entry.book
  const params = { path: { id } }
  const { html } = answered(
    visit,
    await booksApi(visit).GET('/books/library/{id}/content', { params })
  )
  return { id: entry.id, title, authors, sourceUrl, html: safeArticle(html, sourceUrl) }
}

export default function BookArticlePage() {
  const { id, title, authors, sourceUrl, html } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={books} current="/library">
      <title>{title}</title>
      <DetailHeader
        breadcrumb={[{ label: title, href: `/${id}` }, { label: 'Article' }]}
        title={title}
        meta={authors.join(', ') || undefined}
      />
      {sourceUrl && (
        <Button asChild variant="link">
          <a href={sourceUrl} target="_blank" rel="noopener noreferrer">
            Open original ↗
          </a>
        </Button>
      )}
      {html ? (
        // Contained, so that nothing in it can be put over the rest of the page.
        <article
          className="prose max-w-none overflow-x-auto text-fg wrap-anywhere [contain:content]"
          dangerouslySetInnerHTML={{ __html: html }}
        />
      ) : (
        <EmptyState placement="inline">The text of this article isn’t stored here.</EmptyState>
      )}
    </AppFrame>
  )
}
