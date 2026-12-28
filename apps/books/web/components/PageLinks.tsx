import { Button } from '@/components/ui/button'

interface PageLinksProps {
  page: number
  more: boolean
  hrefOf: (page: number) => string
}

/** Leads to the pages before and after this one, where there are any. */
export function PageLinks({ page, more, hrefOf }: PageLinksProps) {
  if (page === 1 && !more) return null
  return (
    <nav aria-label="Pages" className="mt-6 flex items-center justify-center gap-4 text-sm">
      {page > 1 && (
        <Button asChild variant="secondary">
          <a href={hrefOf(page - 1)}>Previous</a>
        </Button>
      )}
      <span className="text-muted">{`Page ${page}`}</span>
      {more && (
        <Button asChild variant="secondary">
          <a href={hrefOf(page + 1)}>Next</a>
        </Button>
      )}
    </nav>
  )
}
