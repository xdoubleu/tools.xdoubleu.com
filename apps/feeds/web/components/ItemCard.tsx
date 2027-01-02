import type { HTMLAttributes, MouseEventHandler, ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'

interface ItemCardProps {
  id: string
  title: string
  /** The page of the item. */
  href: string
  /** Where it came from, and when. */
  source: string
  /** Its buttons. */
  actions: ReactNode
  /** What sits behind the card while it is swiped. */
  behind?: ReactNode
  linkOnClick?: MouseEventHandler<HTMLAnchorElement>
  cardProps?: HTMLAttributes<HTMLDivElement>
  children?: ReactNode
}

/** An item in a list. */
export function ItemCard({
  id,
  title,
  href,
  source,
  actions,
  behind,
  linkOnClick,
  cardProps,
  children
}: ItemCardProps) {
  return (
    <li id={`item-${id}`} className="relative scroll-mt-4 overflow-hidden rounded-2xl">
      {behind && (
        <div
          aria-hidden
          className="pointer-events-none absolute inset-0 flex items-stretch justify-between text-sm font-medium text-white"
        >
          {behind}
        </div>
      )}
      <Card padding="sm" className="relative space-y-1" {...cardProps}>
        <Button
          asChild
          variant="link"
          className="min-w-0 justify-start text-left text-base font-semibold text-fg wrap-anywhere"
        >
          <a href={href} onClick={linkOnClick}>
            {title}
          </a>
        </Button>
        <p className="text-sm text-muted wrap-anywhere">{source}</p>
        {children}
        {actions}
      </Card>
    </li>
  )
}
