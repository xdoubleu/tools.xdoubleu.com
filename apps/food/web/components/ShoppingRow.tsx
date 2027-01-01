import { useRef, useState, type FormEvent } from 'react'
import { Square, SquareCheck } from 'lucide-react'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/dialog'
import { GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { formatQuantity } from '@/lib/format'
import type { Schemas } from '../lib/api.server'
import { linesOf } from '../lib/lines'
import { tickKey } from '../lib/ticks'
import { ItemFields } from './ItemFields'

interface ShoppingRowProps {
  item: Schemas['ShoppingItem']
  ticked: boolean
}

/** An item to tick off, change or remove. */
export function ShoppingRow({ item, ticked }: ShoppingRowProps) {
  const { id, name, amount, unit } = item
  const [line] = linesOf([item])
  const [pressed, setPressed] = useState(ticked)
  const [confirming, setConfirming] = useState(false)
  const removeButton = useRef<HTMLButtonElement>(null)
  const anchor = `item-${tickKey(id)}`
  const key = tickKey(id)
  function tick(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const current = Array.from(
      document.querySelectorAll<HTMLButtonElement>('[data-tick] button[aria-pressed="true"]'),
      (button) => button.value
    ).filter((value) => value !== key)
    const next = pressed ? current : [...current, key]
    document.cookie = `food_ticks=${next.join('.')}; path=/; max-age=31536000; samesite=lax`
    setPressed(!pressed)
  }
  function confirmRemove() {
    setConfirming(false)
    const button = removeButton.current
    button?.form?.requestSubmit(button)
  }
  return (
    <GroupedListItem id={anchor} className="scroll-mt-4 gap-0 py-0 pl-2">
      <form
        method="post"
        action={`#${anchor}`}
        data-tick
        onSubmit={tick}
        className="min-w-0 flex-1 basis-32"
      >
        <Input type="hidden" name="intent" value="tick" readOnly />
        <Button
          type="submit"
          name="key"
          value={key}
          variant="ghost"
          aria-pressed={pressed}
          className="group h-auto min-h-11 w-full justify-start gap-3 whitespace-normal px-2 text-left text-base aria-pressed:text-muted aria-pressed:line-through"
        >
          <Square aria-hidden className="size-5 shrink-0 group-aria-pressed:hidden" />
          <SquareCheck aria-hidden className="hidden size-5 shrink-0 group-aria-pressed:block" />
          <span className="min-w-0 break-words">{formatQuantity(amount, unit, name)}</span>
        </Button>
      </form>
      <details className="open:basis-full open:px-2 open:pb-3">
        <summary
          aria-label={`Edit ${name}`}
          className="inline-flex min-h-11 cursor-pointer items-center px-3 text-sm text-muted"
        >
          Edit
        </summary>
        <KeepPlaceForm anchor={anchor} fields={{ id }} className="space-y-3">
          <Input
            name="item"
            aria-label={`Name of ${name}`}
            defaultValue={name}
            maxLength={200}
            required
          />
          <ItemFields id={anchor} line={line} />
          <div className="flex gap-2">
            <Button type="submit" name="intent" value="change">
              Save
            </Button>
            <Button
              ref={removeButton}
              type="submit"
              name="intent"
              value="remove"
              formNoValidate
              variant="secondary"
              onClick={(event) => {
                event.preventDefault()
                setConfirming(true)
              }}
            >
              Remove
            </Button>
          </div>
        </KeepPlaceForm>
      </details>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={`Remove ${name}?`}
        description="It's taken off the shopping list."
        confirmLabel="Remove"
        destructive
        onConfirm={confirmRemove}
      />
    </GroupedListItem>
  )
}
