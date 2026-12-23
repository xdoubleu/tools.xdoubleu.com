import { cn } from '@/lib/cn'
import { useSlowScreen } from '@/lib/uxTiming'

type SkeletonProps = { className?: string }

/** Placeholder block that reserves a loading region's final size so content doesn't shift in. */
export function Skeleton({ className }: SkeletonProps) {
  useSlowScreen()
  return <div aria-hidden="true" className={cn('animate-pulse rounded-md bg-fg/10', className)} />
}
