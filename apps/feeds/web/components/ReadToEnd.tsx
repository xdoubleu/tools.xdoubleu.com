import { useEffect, useRef, type FormEvent } from 'react'
import { useFetcher } from 'react-router'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

/** Distance from the bottom that counts as reaching the end. */
const END_SLACK = 24

interface ReadToEndProps {
  read: boolean
}

interface EndMeasure {
  scrollHeight: number
  scrollY: number
  innerHeight: number
}

/** Whether the page can scroll, and is near its end. */
export function reachedEnd({ scrollHeight, scrollY, innerHeight }: EndMeasure) {
  if (scrollHeight <= innerHeight) return false
  return scrollHeight - scrollY - innerHeight <= END_SLACK
}

function atPageEnd() {
  return reachedEnd({
    scrollHeight: document.documentElement.scrollHeight,
    scrollY: window.scrollY,
    innerHeight: window.innerHeight
  })
}

function submitterOf(event: FormEvent<HTMLFormElement>) {
  const native = event.nativeEvent
  return native instanceof SubmitEvent && native.submitter instanceof HTMLButtonElement
    ? native.submitter
    : null
}

/** Marks an article read when it is scrolled to the end, while keeping the reading place. */
export function ReadToEnd({ read }: ReadToEndProps) {
  const fetcher = useFetcher()
  const formRef = useRef<HTMLFormElement>(null)

  useEffect(() => {
    if (read) return
    let submitted = false
    function onScroll() {
      const form = formRef.current
      if (!form || submitted || !atPageEnd()) return
      const button = form.querySelector<HTMLButtonElement>('button[value="read"]')
      if (!button) return
      submitted = true
      form.requestSubmit(button)
    }
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [read])

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const data = new FormData(form)
    const submitter = submitterOf(event)
    if (submitter?.name) data.set(submitter.name, submitter.value)
    void fetcher.submit(data, { method: 'post' })
  }

  if (read) {
    return (
      <form method="post" data-keep-place onSubmit={submit} className="flex items-center gap-2">
        <Input type="hidden" name="anchor" value="" readOnly />
        <Input type="hidden" name="stay" value="1" readOnly />
        <Input type="hidden" name="intent" value="unread" readOnly />
        <p className="text-sm text-muted">Marked as read</p>
        <Button type="submit" variant="secondary">
          Undo
        </Button>
      </form>
    )
  }

  return (
    <form ref={formRef} method="post" data-keep-place onSubmit={submit}>
      <Input type="hidden" name="anchor" value="" readOnly />
      <Input type="hidden" name="stay" value="1" readOnly />
      <Input type="hidden" name="finished" value="1" readOnly />
      <Button type="submit" name="intent" value="read">
        Mark read
      </Button>
    </form>
  )
}
