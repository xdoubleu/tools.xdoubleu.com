import { Fragment } from 'react'
import { Link } from '@/components/ui/link'
import { cn } from '@/lib/cn'

export interface BreadcrumbItem {
  label: string
  href?: string
}

type BreadcrumbProps = { items: BreadcrumbItem[]; className?: string }

/**
 * Navigation trail; the last item is the current page. Use instead of
 * one-off "back" links.
 */
export function Breadcrumb({ items, className }: BreadcrumbProps) {
  return (
    <nav
      aria-label="Breadcrumb"
      className={cn('flex flex-wrap items-center gap-2 text-sm text-muted', className)}
    >
      {items.map((item, index) => {
        const isLast = index === items.length - 1
        return (
          <Fragment key={index}>
            {index > 0 && <span aria-hidden="true">/</span>}
            {item.href && !isLast ? (
              <Link
                href={item.href}
                className="inline-flex min-h-11 min-w-11 items-center hover:text-accent sm:min-h-0 sm:min-w-0"
              >
                {item.label}
              </Link>
            ) : (
              <span className={cn(isLast && 'text-fg')} aria-current={isLast ? 'page' : undefined}>
                {item.label}
              </span>
            )}
          </Fragment>
        )
      })}
    </nav>
  )
}
