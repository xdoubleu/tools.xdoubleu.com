import { useState, type FormEvent } from 'react'
import type { Chat } from '@/lib/gen/factory/v1/factory_pb'
import { useChatActions } from '@/hooks/useFactory'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'

interface ChatHandOffDialogProps {
  chat: Chat
  onClose: () => void
  /** The chat once closed, with the task it was handed to. */
  onHandedOff: (chat: Chat) => void
}

/** Closes a chat and files what it changed as a Backlog task: a new one, or the chat's own. */
export default function ChatHandOffDialog({ chat, onClose, onHandedOff }: ChatHandOffDialogProps) {
  const { handOff } = useChatActions()
  const linked = chat.taskId !== ''
  const [title, setTitle] = useState('')
  const [note, setNote] = useState('')
  const [pending, setPending] = useState(false)
  const [failed, setFailed] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setPending(true)
    setFailed(false)
    try {
      const res = await handOff(chat.id, title, note)
      if (res.chat) onHandedOff(res.chat)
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
          <DialogTitle>Hand off as task</DialogTitle>
        </DialogHeader>
        <DialogDescription>
          The chat closes and its changes are committed to the branch below on the runner. Nothing
          is pushed. The task lands in Backlog; move it to Ready when it should run.
        </DialogDescription>
        <form className="space-y-4" onSubmit={(e) => void submit(e)}>
          <p className="text-sm">
            Branch: <code className="break-all">{chat.branch || 'none yet'}</code>
          </p>
          {linked ? (
            <p className="text-sm">The hand-off is added to this chat&apos;s own task.</p>
          ) : (
            <Field label="New task title" htmlFor="handoff-title">
              <Input
                id="handoff-title"
                value={title}
                maxLength={200}
                required
                onChange={(e) => setTitle(e.target.value)}
              />
            </Field>
          )}
          <Field
            label="Note"
            htmlFor="handoff-note"
            hint="Added to the task. What the runner couldn't commit is reported after it closes."
          >
            <Textarea
              id="handoff-note"
              rows={4}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </Field>
          {failed && <Alert tone="danger">Couldn&apos;t hand off the chat. Try again.</Alert>}
          <DialogFooter>
            <Button type="button" variant="secondary" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={pending || (!linked && title.trim() === '')}>
              {pending ? 'Handing off…' : 'Hand off'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
