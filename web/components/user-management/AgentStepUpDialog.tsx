import { useState, type FormEvent } from 'react'
import { Code, ConnectError } from '@connectrpc/connect'
import type { AgentAccount } from '@/lib/gen/factory/v1/agent_accounts_pb'
import { Credentials, failureMessage } from '@/components/user-management/AgentDialog'
import { ConfirmWithPasskey } from '@/components/auth/ConfirmWithPasskey'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'

type AgentStepUpDialogResult = { account?: AgentAccount; clientSecret: string }

interface Props {
  title: string
  description: string
  submitLabel: string
  /** Runs the action. A returned secret is shown once, then Done closes. */
  run: () => Promise<AgentStepUpDialogResult | void>
  onClose: () => void
}

/** Sheet for an agent action that needs a recent sign-in. */
export default function AgentStepUpDialog({
  title,
  description,
  submitLabel,
  run,
  onClose
}: Props) {
  const [pending, setPending] = useState(false)
  const [failure, setFailure] = useState('')
  const [needsPasskey, setNeedsPasskey] = useState(false)
  const [issued, setIssued] = useState<AgentStepUpDialogResult | null>(null)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setPending(true)
    setFailure('')
    setNeedsPasskey(false)
    try {
      const result = await run()
      if (result) setIssued(result)
      else onClose()
    } catch (err) {
      if (ConnectError.from(err).code === Code.FailedPrecondition) setNeedsPasskey(true)
      else setFailure(failureMessage(err, "That didn't work. Try again."))
    }
    setPending(false)
  }

  return (
    <Dialog open onOpenChange={(open) => !open && !issued && onClose()}>
      <DialogContent side="sheet" className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{issued ? 'New secret' : title}</DialogTitle>
          {!issued && <DialogClose />}
        </DialogHeader>
        <DialogDescription className="mb-4">
          {issued ? 'The old secret keeps working for 24 hours.' : description}
        </DialogDescription>
        {issued ? (
          <Credentials created={issued} onDone={onClose} />
        ) : (
          <form className="space-y-4" onSubmit={(e) => void submit(e)}>
            {needsPasskey && <ConfirmWithPasskey next="/user-management/agents" />}
            {failure && <Alert tone="danger">{failure}</Alert>}
            <DialogFooter>
              <Button type="button" variant="secondary" onClick={onClose}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending ? 'Working…' : submitLabel}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}
