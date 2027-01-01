import type { ReactNode } from 'react'
import { useLocation } from 'react-router'
import { Input } from '@/components/ui/input'

interface KeepPlaceFormProps {
  /** The part of the page to come back to when the script can't restore the exact place. */
  anchor: string
  /** What the form sends besides its visible fields. */
  fields?: Record<string, string | number>
  className?: string
  /** Id of the page region the response's same region replaces, in place of a page load. */
  enhance?: string
  children: ReactNode
}

/** A form that changes something on the page, after which the page is where it was. */
export function KeepPlaceForm({
  anchor,
  fields = {},
  className,
  enhance,
  children
}: KeepPlaceFormProps) {
  const { pathname, search } = useLocation()
  const live = enhance
    ? {
        'hx-post': `${pathname}${search}`,
        'hx-target': `#${enhance}`,
        'hx-select': `#${enhance}`,
        'hx-swap': 'outerHTML'
      }
    : {}
  return (
    <form method="post" data-keep-place className={className} {...live}>
      <Input type="hidden" name="anchor" value={anchor} readOnly />
      {Object.entries(fields).map(([name, value]) => (
        <Input key={name} type="hidden" name={name} value={value} readOnly />
      ))}
      {children}
    </form>
  )
}
