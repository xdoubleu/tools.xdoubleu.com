import { useState, type FormEvent } from 'react'
import { WaitKind, type Task } from '@/lib/gen/factory/v1/factory_pb'
import { WAIT_KINDS, waitParams } from '@/lib/factory/board'
import type { WaitFields } from '@/hooks/useFactory'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'

interface WaitDialogProps {
  task: Task
  /** Puts the wait on the task, in its column; a rejection shows as an error and keeps the dialog open. */
  onSubmit: (wait: WaitFields) => Promise<void>
  onClose: () => void
}

/** Asks what a task is waiting on before it carries a wait. */
export default function WaitDialog({ task, onSubmit, onClose }: WaitDialogProps) {
  const [kind, setKind] = useState<WaitKind>(WaitKind.TASKS)
  const [taskIds, setTaskIds] = useState('')
  const [text, setText] = useState('')
  const [reviewAt, setReviewAt] = useState('')
  const [pending, setPending] = useState(false)
  const [failed, setFailed] = useState(false)

  const params = waitParams(kind, taskIds, text, reviewAt)
  const ready = params.text !== '' && (kind !== WaitKind.TASKS || params.taskIds.length > 0)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setPending(true)
    setFailed(false)
    try {
      await onSubmit(params)
      onClose()
    } catch {
      setFailed(true)
      setPending(false)
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent side="sheet" className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Wait: {task.title}</DialogTitle>
        </DialogHeader>
        <form className="space-y-4" onSubmit={(e) => void submit(e)}>
          <Field label="Waiting on" htmlFor="wait-kind">
            <Select id="wait-kind" value={kind} onChange={(e) => setKind(Number(e.target.value))}>
              {WAIT_KINDS.map((k) => (
                <option key={k.kind} value={k.kind}>
                  {k.label}
                </option>
              ))}
            </Select>
          </Field>
          {kind === WaitKind.TASKS && (
            <Field label="Tasks" htmlFor="wait-tasks" hint="Ids such as T-142, comma-separated.">
              <Input id="wait-tasks" value={taskIds} onChange={(e) => setTaskIds(e.target.value)} />
            </Field>
          )}
          <Field label="Reason" htmlFor="wait-text">
            <Input
              id="wait-text"
              value={text}
              maxLength={200}
              onChange={(e) => setText(e.target.value)}
            />
          </Field>
          <Field label="Look again on" htmlFor="wait-review" hint="Optional.">
            <Input
              id="wait-review"
              type="date"
              value={reviewAt}
              onChange={(e) => setReviewAt(e.target.value)}
            />
          </Field>
          {failed && <Alert tone="danger">Couldn&apos;t set the wait. Try again.</Alert>}
          <DialogFooter>
            <Button type="button" variant="secondary" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={pending || !ready}>
              {pending ? 'Saving…' : 'Set wait'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
