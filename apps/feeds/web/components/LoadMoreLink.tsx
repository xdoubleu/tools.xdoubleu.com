import { Button } from '@/components/ui/button'

type LoadMoreLinkProps = { href?: string; last?: string }

/** Opens the page with more items, at the last one that was on it already. */
export function LoadMoreLink({ href, last }: LoadMoreLinkProps) {
  if (!href) return null
  return (
    <div className="mt-6 flex justify-center">
      <Button asChild variant="secondary">
        <a href={`${href}#item-${last}`}>Load more</a>
      </Button>
    </div>
  )
}
