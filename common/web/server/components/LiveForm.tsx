import type { FormEvent, ReactNode } from 'react'
import { useSubmit } from 'react-router'
import { Input } from '@/components/ui/input'
import { rememberPlace } from '../lib/keepPlace'

interface LiveFormProps {
  /** Where the form posts; the current page when left out. */
  action?: string
  /** Hidden fields sent with it. */
  fields?: Record<string, string | number>
  className?: string
  children: ReactNode
}

/** A keep-place form that updates the page through React Router without a page load. */
export function LiveForm({ action, fields = {}, className, children }: LiveFormProps) {
  const submit = useSubmit()
  function onSubmit(event: FormEvent<HTMLFormElement>) {
    const form = event.currentTarget
    rememberPlace(form)
    event.preventDefault()
    const native = event.nativeEvent
    const submitter =
      native instanceof SubmitEvent &&
      (native.submitter instanceof HTMLButtonElement ||
        native.submitter instanceof HTMLInputElement)
        ? native.submitter
        : form
    void submit(submitter, { preventScrollReset: true })
  }
  return (
    <form method="post" action={action} data-keep-place className={className} onSubmit={onSubmit}>
      {Object.entries(fields).map(([name, value]) => (
        <Input key={name} type="hidden" name={name} value={String(value)} readOnly />
      ))}
      {children}
    </form>
  )
}
