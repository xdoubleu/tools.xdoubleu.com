import { useEffect, useRef, useState } from 'react'
import type { ChatItem } from '@/lib/factory/chat'
import { Alert } from '@/components/ui/alert'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { Textarea } from '@/components/ui/textarea'

const DRAFT_PROMPT =
  'Summarise this chat as a short comment for the task: what was decided or done and what is left. Reply with the summary only.'

interface ChatSummaryDialogProps {
  open: boolean
  /** The chat's state; the agent is only asked for a draft while it is idle. */
  state: string
  items: ChatItem[]
  send: (text: string) => Promise<unknown>
  pending: boolean
  failed: boolean
  onOpenChange: (open: boolean) => void
  /** Closes the chat, posting the (possibly empty) summary on its task. */
  onPost: (summary: string) => void
}

const newestSeq = (items: ChatItem[]) => items[items.length - 1]?.seq ?? 0

function newestAgentText(items: ChatItem[], after: number): string {
  for (let i = items.length - 1; i >= 0; i--) {
    const item = items[i]
    if (item?.type === 'agent' && item.seq > after) return item.text.trim()
  }
  return ''
}

/** Asks the agent to draft the task summary on open and lets the person edit it before the chat closes. */
export default function ChatSummaryDialog({
  open,
  state,
  items,
  send,
  pending,
  failed,
  onOpenChange,
  onPost
}: ChatSummaryDialogProps) {
  const [text, setText] = useState('')
  const [drafting, setDrafting] = useState(false)
  const [edited, setEdited] = useState(false)
  const asked = useRef(false)
  const baseline = useRef(0)
  const sawBusy = useRef(false)

  useEffect(() => {
    if (!open || asked.current || state !== 'idle') return
    asked.current = true
    baseline.current = newestSeq(items)
    setDrafting(true)
    send(DRAFT_PROMPT).catch(() => setDrafting(false))
  }, [open, state, items, send])

  useEffect(() => {
    if (!drafting) return
    if (state !== 'idle') {
      sawBusy.current = true
      return
    }
    if (!sawBusy.current) return
    setDrafting(false)
    const draft = newestAgentText(items, baseline.current)
    if (draft && !edited) setText(draft)
  }, [drafting, state, items, edited])

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title="Close and post a summary?"
      description="The agent drafts a summary of this chat. Edit it; it is posted on the task, then the chat closes. Leave it empty to post nothing."
      confirmLabel="Post and close"
      pendingLabel="Closing…"
      destructive
      pending={pending}
      onConfirm={() => onPost(text.trim())}
    >
      <Field label="Summary" htmlFor="chat-summary" className="mt-4">
        <Textarea
          id="chat-summary"
          rows={8}
          value={text}
          placeholder={drafting ? 'The agent is drafting…' : 'What this chat settled'}
          onChange={(e) => {
            setEdited(true)
            setText(e.target.value)
          }}
        />
      </Field>
      {failed && <Alert tone="danger">That didn&apos;t go through. Try again.</Alert>}
    </ConfirmDialog>
  )
}
