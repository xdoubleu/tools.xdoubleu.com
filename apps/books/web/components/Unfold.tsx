import type { ReactNode } from 'react'

interface UnfoldProps {
  title: string
  open?: boolean
  children: ReactNode
}

/** A part of the page that opens with a tap, also without a script. */
export function Unfold({ title, open = false, children }: UnfoldProps) {
  return (
    <details open={open}>
      <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium">
        {title}
      </summary>
      <div className="space-y-3 pt-1">{children}</div>
    </details>
  )
}
