import { useState, type FormEvent } from 'react'
import { useFactoryActions, useFactoryAgents, useFactoryTask } from '@/hooks/useFactory'
import {
  type Job,
  type PullRequest,
  type Task,
  type TaskSignal
} from '@/lib/gen/factory/v1/factory_pb'
import {
  accountsOf,
  actorLabel,
  jobActive,
  jobLimitNote,
  jobRunner,
  deployBadge,
  jobStatusLabel,
  priorityLabel,
  pullRequestLabel,
  pullRequestLine,
  signalBadge,
  signalKey,
  signalLabel,
  statusLabel
} from '@/lib/factory/board'
import { MoveSelect } from '@/components/factory/MoveSelect'
import JobLog from '@/components/factory/JobLog'
import TaskDialog from '@/components/factory/TaskDialog'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { Textarea } from '@/components/ui/textarea'

type CommentFormProps = { taskId: string }

function CommentForm({ taskId }: CommentFormProps) {
  const { comment } = useFactoryActions()
  const [body, setBody] = useState('')
  const [pending, setPending] = useState(false)
  const [failed, setFailed] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setPending(true)
    setFailed(false)
    try {
      await comment(taskId, body)
      setBody('')
    } catch {
      setFailed(true)
    }
    setPending(false)
  }

  return (
    <form className="space-y-2" onSubmit={(e) => void submit(e)}>
      <Field label="Add a comment" htmlFor="task-comment">
        <Textarea
          id="task-comment"
          rows={3}
          value={body}
          onChange={(e) => setBody(e.target.value)}
        />
      </Field>
      {failed && <Alert tone="danger">Couldn&apos;t post the comment. Try again.</Alert>}
      <Button type="submit" disabled={pending || body.trim() === ''}>
        {pending ? 'Posting…' : 'Comment'}
      </Button>
    </form>
  )
}

type PullRequestsProps = { pulls: PullRequest[] }

/** Every pull request of the task, each a link to GitHub with where its checks stand. */
function PullRequests({ pulls }: PullRequestsProps) {
  if (pulls.length === 0) return null
  return (
    <section className="space-y-1" aria-label="Pull requests">
      {pulls.map((pr) => (
        <p
          key={pr.url}
          className="flex flex-wrap items-center break-words text-xs"
          data-testid="task-pr"
        >
          <Button asChild variant="link" className="h-auto p-0 text-xs">
            <a href={pr.url} target="_blank" rel="noopener noreferrer">
              Pull request {pullRequestLabel(pr.url)}
            </a>
          </Button>
          {pullRequestLine(pr) && <span className="text-muted"> · {pullRequestLine(pr)}</span>}
        </p>
      ))}
    </section>
  )
}

type SignalsProps = { signals: TaskSignal[] }

/** The task's source events, each a link with whether it is still open. */
function Signals({ signals }: SignalsProps) {
  if (signals.length === 0) return null
  return (
    <section className="space-y-1" aria-label="Source events">
      {signals.map((s) => {
        const badge = signalBadge(s)
        return (
          <p
            key={signalKey(s)}
            className="flex flex-wrap items-center gap-2 text-xs"
            data-testid="task-signal"
          >
            {s.url ? (
              <Button asChild variant="link" className="h-auto p-0 text-xs">
                <a href={s.url} target="_blank" rel="noopener noreferrer">
                  {signalLabel(s)}
                </a>
              </Button>
            ) : (
              <span>{signalLabel(s)}</span>
            )}
            <Badge variant={badge.variant} data-testid="signal-state">
              {badge.label}
            </Badge>
          </p>
        )
      })}
    </section>
  )
}

type RunSectionProps = { taskId: string; latest: Job | undefined }

/** Run the task on the runner, and what its latest job is doing. */
function RunSection({ taskId, latest }: RunSectionProps) {
  const { run, stop } = useFactoryActions()
  const [pending, setPending] = useState(false)
  const [stopping, setStopping] = useState(false)
  const [error, setError] = useState('')
  const active = jobActive(latest)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setPending(true)
    setError('')
    try {
      await run(taskId)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Couldn\u2019t run the task. Try again.')
    }
    setPending(false)
  }

  const halt = async () => {
    setStopping(true)
    setError('')
    try {
      await stop(taskId)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Couldn\u2019t stop the job. Try again.')
    }
    setStopping(false)
  }

  return (
    <Card variant="inset" padding="md" className="space-y-2" aria-label="Run">
      {latest && (
        <p className="break-words text-xs text-muted" data-testid="job-status">
          Job {jobStatusLabel(latest.status).toLowerCase()} · {latest.branch}
          {jobRunner(latest) && ` · ${jobRunner(latest)}`}
          {jobLimitNote(latest) && ` · ${jobLimitNote(latest)}`}
        </p>
      )}
      {latest && <JobLog jobId={latest.id} active={active} />}
      <form className="space-y-2" onSubmit={(e) => void submit(e)}>
        {error && <Alert tone="danger">{error}</Alert>}
        <div className="flex flex-wrap gap-2">
          <Button type="submit" disabled={pending || active}>
            {pending ? 'Queuing…' : active ? 'Running…' : 'Run'}
          </Button>
          {active && (
            <Button
              type="button"
              variant="destructive"
              disabled={stopping}
              onClick={() => void halt()}
            >
              {stopping ? 'Stopping…' : 'Stop'}
            </Button>
          )}
        </div>
      </form>
    </Card>
  )
}

type TaskIdProps = { id: string }

/** The task id (T-142) with a button that copies it. */
function TaskId({ id }: TaskIdProps) {
  const [copied, setCopied] = useState(false)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(id)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      // Clipboard access can be denied; the id stays visible.
    }
  }

  return (
    <div className="flex items-center gap-2 text-xs text-muted">
      <span data-testid="task-id">{id}</span>
      <Button variant="secondary" size="sm" onClick={() => void copy()}>
        {copied ? 'Copied' : 'Copy id'}
      </Button>
    </div>
  )
}

interface TaskDetailProps {
  id: string
  onClose: () => void
}

type DeployBadgeProps = { task: Task }

/** A task's description, comments and controls, in a sheet. */
function DeployBadge({ task }: DeployBadgeProps) {
  const deploy = deployBadge(task)
  if (!deploy) return null
  return (
    <Badge variant={deploy.variant} data-testid="deploy-badge">
      {deploy.label}
    </Badge>
  )
}

export default function TaskDetail({ id, onClose }: TaskDetailProps) {
  const { data, error, isLoading } = useFactoryTask(id)
  const agents = accountsOf(useFactoryAgents().data)
  const [editing, setEditing] = useState(false)
  const task = data?.task

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent side="sheet" className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{task?.title ?? 'Task'}</DialogTitle>
          <DialogClose />
        </DialogHeader>
        <DialogDescription className="mb-4">
          {task
            ? `${statusLabel(task.status)} · ${actorLabel(task.createdBy, agents)}`
            : 'Task details'}
        </DialogDescription>
        {error && !data && <ErrorState what="the task" />}
        {isLoading && !data && <LoadingState label="task" />}
        {task && data && (
          <div className="space-y-4">
            <TaskId id={task.id} />
            <div className="flex flex-wrap items-center gap-2">
              <Badge>{priorityLabel(task.priority)}</Badge>
              <DeployBadge task={task} />
              {task.labels.map((l) => (
                <Badge key={l} variant="secondary">
                  {l}
                </Badge>
              ))}
            </div>
            <Signals signals={task.signals} />
            <p className="whitespace-pre-wrap break-words text-sm">
              {task.body || 'No description.'}
            </p>
            <MoveSelect task={task} />
            <Button variant="secondary" onClick={() => setEditing(true)}>
              Edit
            </Button>
            <PullRequests pulls={data.pullRequests} />
            <RunSection taskId={task.id} latest={data.jobs[0]} />
            <section className="space-y-2" aria-label="Comments">
              {data.comments.length === 0 ? (
                <EmptyState placement="inline">No comments yet.</EmptyState>
              ) : (
                data.comments.map((c) => (
                  <Card key={c.id} variant="inset">
                    <p className="text-xs text-muted">{actorLabel(c.author, agents)}</p>
                    <p className="whitespace-pre-wrap break-words text-sm">{c.body}</p>
                  </Card>
                ))
              )}
            </section>
            <CommentForm taskId={task.id} />
          </div>
        )}
        {editing && task && data && (
          <TaskDialog task={task} body={task.body} onClose={() => setEditing(false)} />
        )}
      </DialogContent>
    </Dialog>
  )
}
