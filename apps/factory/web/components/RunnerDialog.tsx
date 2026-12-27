import { useState, type FormEvent } from 'react'
import { Code, ConnectError } from '@connectrpc/connect'
import type { CreateRunnerResponse } from '@/lib/gen/factory/v1/runners_pb'
import { useFactoryActions } from '../hooks/useFactory'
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
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'

function failureMessage(err: unknown): string {
  const error = ConnectError.from(err)
  if (error.code === Code.Unauthenticated) return 'Your session has expired. Sign in again.'
  if (error.code === Code.AlreadyExists) {
    return 'A runner is already active. Revoke it before pairing another.'
  }
  if (error.code === Code.InvalidArgument) return error.rawMessage
  return "Couldn't create the runner. Try again."
}

type PairingCodeProps = { created: CreateRunnerResponse; onDone: () => void }

/** The pairing code of a new runner; it can't be shown again. */
function PairingCode({ created, onDone }: PairingCodeProps) {
  return (
    <div className="space-y-4">
      <Alert tone="warn">
        This code works once and expires in 10 minutes. It can&apos;t be shown again.
      </Alert>
      <Field label="Pairing code" htmlFor="runner-pairing-code">
        <Input id="runner-pairing-code" readOnly value={created.pairingCode} />
      </Field>
      <p className="break-words text-sm text-muted">
        On the Mac, choose <code>Pair…</code> in the Factory Runner menu bar icon and enter this
        code.
      </p>
      <DialogFooter>
        <Button type="button" onClick={onDone}>
          Done
        </Button>
      </DialogFooter>
    </div>
  )
}

type RunnerDialogProps = { onClose: () => void }

/** Create sheet: a name, then the pairing code once. */
export default function RunnerDialog({ onClose }: RunnerDialogProps) {
  const { createRunner } = useFactoryActions()
  const [name, setName] = useState('')
  const [pending, setPending] = useState(false)
  const [failure, setFailure] = useState('')
  const [needsPasskey, setNeedsPasskey] = useState(false)
  const [created, setCreated] = useState<CreateRunnerResponse | null>(null)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setPending(true)
    setFailure('')
    setNeedsPasskey(false)
    try {
      setCreated(await createRunner(name))
    } catch (err) {
      if (ConnectError.from(err).code === Code.FailedPrecondition) setNeedsPasskey(true)
      else setFailure(failureMessage(err))
    }
    setPending(false)
  }

  // Once the pairing code is shown only Done closes the sheet: it can't be shown again.
  return (
    <Dialog open onOpenChange={(open) => !open && !created && onClose()}>
      <DialogContent side="sheet" className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{created ? 'Runner created' : 'Pair a runner'}</DialogTitle>
          {!created && <DialogClose />}
        </DialogHeader>
        <DialogDescription className="mb-4">
          {created
            ? 'Pair the Mac with this code.'
            : 'The runner is the daemon on your Mac that will run jobs.'}
        </DialogDescription>
        {created ? (
          <PairingCode created={created} onDone={onClose} />
        ) : (
          <form className="space-y-4" onSubmit={(e) => void submit(e)}>
            <Field label="Name" htmlFor="runner-name">
              <Input
                id="runner-name"
                value={name}
                maxLength={80}
                required
                onChange={(e) => setName(e.target.value)}
              />
            </Field>
            {needsPasskey && <ConfirmWithPasskey next="/factory/runners" />}
            {failure && <Alert tone="danger">{failure}</Alert>}
            <DialogFooter>
              <Button type="button" variant="secondary" onClick={onClose}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending || name.trim() === ''}>
                {pending ? 'Creating…' : 'Create'}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}
