import type { ReactNode } from 'react'
import { Input } from '@/components/ui/input'
import { keepPlaceSubmit } from '../lib/keepPlace'

interface KeepPlaceFormProps {
  /** The part of the page to come back to when the script can't restore the exact place. */
  anchor: string
  /** What the form sends besides its visible fields. */
  fields?: Record<string, string | number>
  className?: string
  children: ReactNode
}

/** A form that changes something on the page, after which the page is where it was. */
export function KeepPlaceForm({ anchor, fields = {}, className, children }: KeepPlaceFormProps) {
  return (
    <form method="post" data-keep-place className={className} onSubmit={keepPlaceSubmit}>
      <Input type="hidden" name="anchor" value={anchor} readOnly />
      {Object.entries(fields).map(([name, value]) => (
        <Input key={name} type="hidden" name={name} value={value} readOnly />
      ))}
      {children}
    </form>
  )
}
