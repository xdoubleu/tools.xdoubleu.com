import { useEffect, useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/cn'
import type { Schemas } from '../lib/api.server'
import { splitQuickAdd } from '../lib/format'
import { previewQuickAdd } from '../lib/quickAdd'
import { QuickAddPreview } from './QuickAddPreview'

/** The input's id, so the q shortcut can put the cursor in it. */
const QUICK_ADD_ID = 'quick-add'

interface QuickAddProps {
  /** The line to keep after it was refused. */
  line?: string
  error?: string
}

/** Quick add over a list: typing shows what the line would become, and the form works on its own. */
export function QuickAdd({ line = '', error }: QuickAddProps) {
  const [text, setText] = useState(line)
  const [parsed, setParsed] = useState<Schemas['Parsed']>()
  const trimmed = text.trim()

  useEffect(() => {
    if (!trimmed) {
      setParsed(undefined)
      return
    }
    const controller = new AbortController()
    void previewQuickAdd(trimmed, controller.signal)
      .then((found) => {
        if (!controller.signal.aborted) setParsed(found)
      })
      .catch(() => undefined)
    return () => controller.abort()
  }, [trimmed])

  return (
    <form method="post" data-quick-add className="mb-4 space-y-2">
      <Input type="hidden" name="intent" value="quick-add" readOnly />
      <Field label="Add a task" htmlFor={QUICK_ADD_ID}>
        <div className="flex gap-2">
          <Input
            id={QUICK_ADD_ID}
            name="line"
            value={text}
            onChange={(event) => setText(event.target.value)}
            placeholder="Pay rent tomorrow #home @bills p1"
            autoComplete="off"
            required
            className="min-w-0 flex-1"
          />
          <Button type="submit">Add</Button>
        </div>
      </Field>
      {error && <Alert tone="danger">{error}</Alert>}
      <div aria-live="polite" className="space-y-2">
        {trimmed && (
          <p className="break-words text-sm">
            {splitQuickAdd(text).map((part, index) => (
              <span
                key={index}
                className={cn(part.token && 'rounded bg-accent/10 px-0.5 text-accent')}
              >
                {part.text}
              </span>
            ))}
          </p>
        )}
        {parsed && <QuickAddPreview parsed={parsed} />}
      </div>
    </form>
  )
}
