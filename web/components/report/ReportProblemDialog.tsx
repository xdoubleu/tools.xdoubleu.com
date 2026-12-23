import { useState, type FormEvent } from 'react'
import { Code, ConnectError } from '@connectrpc/connect'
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
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { Textarea } from '@/components/ui/textarea'
import { usePathname } from '@/hooks/navigation'
import { createServiceClient } from '@/lib/client'
import { ReportKind, ReportService } from '@/lib/gen/factory/v1/reports_pb'
import { reportContext } from '@/lib/report/context'

type Kind = 'bug' | 'idea'

const KINDS = { bug: ReportKind.BUG, idea: ReportKind.IDEA }

function failureMessage(err: unknown): string {
  const e = ConnectError.from(err)
  if (e.code === Code.InvalidArgument) return e.rawMessage
  return "Couldn't send the report. Try again."
}

type ReportProblemDialogProps = { onClose: () => void }

/** Sheet for telling the maintainer about a bug or an idea, with where you were attached. */
export default function ReportProblemDialog({ onClose }: ReportProblemDialogProps) {
  const pathname = usePathname()
  const [kind, setKind] = useState<Kind>('bug')
  const [text, setText] = useState('')
  const [pending, setPending] = useState(false)
  const [failure, setFailure] = useState('')
  const [taskId, setTaskId] = useState('')

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setPending(true)
    setFailure('')
    try {
      const res = await createServiceClient(ReportService).reportProblem({
        kind: KINDS[kind],
        text: text.trim(),
        context: reportContext(pathname)
      })
      setTaskId(res.taskId)
    } catch (err) {
      setFailure(failureMessage(err))
    } finally {
      setPending(false)
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent side="sheet" className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Report a problem</DialogTitle>
        </DialogHeader>
        <DialogDescription>
          Tell us what went wrong or what you'd like. The page you're on and your recent steps
          (never what you typed) come along.
        </DialogDescription>
        {taskId ? (
          <div className="space-y-4">
            <Alert tone="success">Thanks, we filed it as {taskId}.</Alert>
            <DialogFooter>
              <Button type="button" onClick={onClose}>
                Close
              </Button>
            </DialogFooter>
          </div>
        ) : (
          <form className="space-y-4" onSubmit={(e) => void submit(e)}>
            <SegmentedTabs
              aria-label="Kind of report"
              value={kind}
              onChange={setKind}
              options={[
                { value: 'bug', label: 'Bug' },
                { value: 'idea', label: 'Idea' }
              ]}
            />
            <Field label="What happened?" htmlFor="report-text">
              <Textarea
                id="report-text"
                rows={5}
                value={text}
                required
                onChange={(e) => setText(e.target.value)}
              />
            </Field>
            {failure && <Alert tone="danger">{failure}</Alert>}
            <DialogFooter>
              <Button type="button" variant="secondary" onClick={onClose}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending || text.trim() === ''}>
                {pending ? 'Sending…' : 'Send report'}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}
