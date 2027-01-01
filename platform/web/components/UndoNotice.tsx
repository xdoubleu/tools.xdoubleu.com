import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

interface UndoFields extends Record<string, string> {
  /** Where the page lands. */
  anchor: string
}

interface UndoNoticeProps {
  message: string
  /** The page whose action undoes it. */
  page: string
  /** The intent that does. */
  undo: string
  /** What that needs to know. */
  fields: UndoFields
  /** Id of the page region the response's same region replaces, in place of a page load. */
  enhance?: string
}

/** Says what just happened, at the bottom of the screen, and offers to undo it. */
export function UndoNotice({ message, page, undo, fields, enhance }: UndoNoticeProps) {
  const live = enhance
    ? {
        'hx-post': page,
        'hx-target': `#${enhance}`,
        'hx-select': `#${enhance}`,
        'hx-swap': 'outerHTML'
      }
    : {}
  return (
    <form
      method="post"
      action={page}
      data-keep-place
      className="fixed inset-x-4 bottom-[calc(env(safe-area-inset-bottom)+1rem)] z-40 mx-auto flex max-w-sm items-center justify-between gap-3 rounded-xl bg-fg py-1 pr-1 pl-4 text-sm text-bg shadow-card"
      {...live}
    >
      <span role="status" className="min-w-0 truncate">
        {message}
      </span>
      {Object.entries(fields).map(([name, value]) => (
        <Input key={name} type="hidden" name={name} value={value} readOnly />
      ))}
      <Button type="submit" name="intent" value={undo} variant="ghost" className="text-bg">
        Undo
      </Button>
    </form>
  )
}
