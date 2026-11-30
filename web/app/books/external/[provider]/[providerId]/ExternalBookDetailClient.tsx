import { useState } from 'react'
import { useRouter } from '@/hooks/navigation'
import { mutate } from 'swr'
import { useExternalBook } from '@/hooks/useBooks'
import { Artwork } from '@/components/ui/artwork'
import BookDescription from '@/components/books/BookDescription'
import { AddSeriesButton } from '@/components/books/SeriesActions'
import BookDialog from '@/components/books/BookDialog'
import { Badge } from '@/components/ui/badge'
import { Breadcrumb, type BreadcrumbItem } from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { swrKeys } from '@/lib/swrKeys'
import { providerLabel } from '@/lib/books/bookShelves'

interface ExternalBookDetailClientProps {
  provider: string
  providerId: string
}

export default function ExternalBookDetailClient({
  provider,
  providerId
}: ExternalBookDetailClientProps) {
  const { data, error, isLoading } = useExternalBook(provider, providerId)
  const [showAddDialog, setShowAddDialog] = useState(false)
  const router = useRouter()

  const book = data?.result

  const breadcrumbItems: BreadcrumbItem[] = [
    { label: 'Books', href: '/books/library' },
    { label: 'Library', href: '/books/library' },
    { label: book?.title ?? 'Book' }
  ]

  return (
    <PageContainer>
      <Breadcrumb items={breadcrumbItems} />

      {isLoading && <LoadingState label="book" placement="page" />}
      {error && <ErrorState what="book" placement="page" />}
      {!isLoading && !error && !book && <EmptyState>Book not found.</EmptyState>}

      {book && (
        <>
          <div className="mt-6 flex flex-col gap-6 sm:flex-row sm:items-start">
            <div className="shrink-0">
              <Artwork
                src={book.coverUrl}
                title={book.title}
                alt={book.title}
                initials={2}
                size="lg"
              />
            </div>

            <div className="flex-1 min-w-0">
              <PageHeader
                title={book.title}
                description={book.authors.length > 0 ? book.authors.join(', ') : undefined}
                className="mb-0"
              />

              <Badge variant="secondary" className="mt-3">
                {providerLabel(book.provider)}
              </Badge>

              {book.isbn13 && <p className="mt-2 text-xs text-muted">ISBN: {book.isbn13}</p>}

              <div className="mt-4 flex flex-wrap items-center gap-2">
                <Button type="button" onClick={() => setShowAddDialog(true)}>
                  Add to library
                </Button>
                {book.seriesName && <AddSeriesButton name={book.seriesName} />}
              </div>
            </div>
          </div>

          <section className="mt-8">
            <SectionHeading className="mb-3">Description</SectionHeading>
            {book.description ? (
              <BookDescription description={book.description} />
            ) : (
              <EmptyState placement="inline">No description available.</EmptyState>
            )}
          </section>
        </>
      )}

      {showAddDialog && book && (
        <BookDialog
          book={book}
          onClose={() => setShowAddDialog(false)}
          onAdded={() => {
            setShowAddDialog(false)
            void mutate(swrKeys.books)
            router.push('/books/library')
          }}
        />
      )}
    </PageContainer>
  )
}
