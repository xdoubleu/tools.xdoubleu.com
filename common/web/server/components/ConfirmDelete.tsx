import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

interface ConfirmDeleteProps {
  /** Names what goes: "task". */
  what: string
  /** What else goes with it. */
  note: string
  /** Hidden fields that say which one. */
  fields?: Record<string, string>
}

/** Deleting takes two taps: the first opens this and tells what goes. */
export function ConfirmDelete({ what, note, fields = {} }: ConfirmDeleteProps) {
  return (
    <details>
      <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium text-danger">
        {`Delete ${what}…`}
      </summary>
      <form method="post" className="space-y-2">
        {Object.entries(fields).map(([name, value]) => (
          <Input key={name} type="hidden" name={name} value={value} readOnly />
        ))}
        <p className="text-sm text-muted">{note}</p>
        <Button type="submit" name="intent" value="delete" variant="destructive">
          Delete
        </Button>
      </form>
    </details>
  )
}
