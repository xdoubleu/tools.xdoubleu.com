import type { ReactNode } from 'react'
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
  children?: ReactNode
}

/** An item in a list. */
export function ItemCard({ id, title, href, source, actions, children }: ItemCardProps) {
  return (
    <li id={`item-${id}`} className="scroll-mt-4">
      <Card padding="sm" className="space-y-1">
        <Button
          asChild
          variant="link"
          className="min-w-0 justify-start text-left text-base font-semibold text-fg wrap-anywhere"
        >
          <a href={href}>{title}</a>
        </Button>
        <p className="text-sm text-muted wrap-anywhere">{source}</p>
        {children}
        {actions}
      </Card>
    </li>
  )
}
