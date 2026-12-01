import { type ReactNode } from 'react'
import { cn } from '@/lib/cn'

const COLUMNS = {
  1: 'grid-cols-1',
  2: 'grid-cols-1 sm:grid-cols-2',
  3: 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3'
} as const

interface CollectionGridProps {
  children: ReactNode
  /** Widest column count; `1` for a collection in a narrow column. */
  columns?: keyof typeof COLUMNS
}

/** The responsive grid of a collection's `ItemCard`s: one column on phones, two, then three. */
function CollectionGrid({ children, columns = 3 }: CollectionGridProps) {
  return <div className={cn('grid gap-3', COLUMNS[columns])}>{children}</div>
}

export { CollectionGrid }
export type { CollectionGridProps }
