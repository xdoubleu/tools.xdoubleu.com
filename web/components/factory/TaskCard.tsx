import { useState, type DragEvent } from 'react'
import { TaskPriority, TaskStatus, type Repo, type Task } from '@/lib/gen/factory/v1/factory_pb'
import {
  cardLabels,
  deployBadge,
  epicName,
  isEpicLabel,
  isProductLabel,
  isTypeLabel,
  prBadge,
  priorityLabel,
  pullRequestLabel,
  repoLabel
} from '@/lib/factory/board'
import { useFactoryActions } from '@/hooks/useFactory'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { FieldError } from '@/components/ui/field-error'
import { Card } from '@/components/ui/card'
import { cn } from '@/lib/cn'
import { pluralize } from '@/lib/format'

const PRIORITY_VARIANT: Partial<Record<TaskPriority, 'danger' | 'warn' | 'secondary'>> = {
  [TaskPriority.P0]: 'danger',
  [TaskPriority.P1]: 'warn',
  [TaskPriority.P2]: 'secondary'
}

const TYPE_VARIANT: Record<string, 'danger' | 'success' | 'default'> = {
  bug: 'danger',
  feature: 'success'
}

interface TaskCardProps {
  task: Task
  /** Shown on the card when the board mixes several repos. */
  repo?: Repo
  /** A Ready task of a repo with auto pickup whose text no human has approved yet. */
  awaitingApproval?: boolean
  /** What the task waits on, as a chip. */
  waitLabel?: string
  /** Opens the dialog that puts a wait on the task. */
  onWait?: (task: Task) => void
  /** Set by the board while this task is being dragged, to dim the source card. */
  dragging?: boolean
  onOpen: (id: string) => void
  onDragStart: (event: DragEvent<HTMLDivElement>, task: Task) => void
  onDragEnd: () => void
}

export default function TaskCard({
  task,
  repo,
  awaitingApproval,
  waitLabel,
  onWait,
  dragging,
  onOpen,
  onDragStart,
  onDragEnd
}: TaskCardProps) {
  const pr = prBadge(task)
  const deploy = deployBadge(task)
  const { move } = useFactoryActions()
  const [retrying, setRetrying] = useState(false)
  const [retryError, setRetryError] = useState('')
  const [waitError, setWaitError] = useState('')

  // Retry pickup is a fresh Ready move: it clears the block reason server-side.
  const retryPickup = async () => {
    setRetryError('')
    setRetrying(true)
    try {
      await move(task.id, TaskStatus.READY)
    } catch {
      setRetryError('Couldn\u2019t retry pickup. Try again.')
    } finally {
      setRetrying(false)
    }
  }

  // Moving a task to its own column ends its wait.
  const stopWaiting = async () => {
    setWaitError('')
    try {
      await move(task.id, task.status)
    } catch {
      setWaitError('Couldn\u2019t end the wait. Try again.')
    }
  }

  return (
    <Card
      variant="inset"
      className={cn('space-y-2', dragging && 'opacity-40')}
      draggable
      onDragStart={(e) => onDragStart(e, task)}
      onDragEnd={onDragEnd}
    >
      <Button
        variant="link"
        className="h-auto w-full justify-start whitespace-normal p-0 text-left font-medium"
        onClick={() => onOpen(task.id)}
      >
        {task.title}
      </Button>
      <p className="break-words text-xs text-muted">
        <span data-testid="task-id">{task.id}</span>
        {repo && (
          <>
            {' · '}
            <span>{repoLabel(repo)}</span>
          </>
        )}
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant={PRIORITY_VARIANT[task.priority] ?? 'secondary'}>
          {priorityLabel(task.priority)}
        </Badge>
        {waitLabel && (
          <Badge variant="warn" className="max-w-full whitespace-normal" data-testid="wait-chip">
            {waitLabel}
          </Badge>
        )}
        {pr && (
          <Badge variant={pr.variant} data-testid="pr-badge">
            {pr.label}
          </Badge>
        )}
        {task.prUrl && (
          <Button asChild variant="link" className="h-auto p-0 text-xs">
            <a
              href={task.prUrl}
              target="_blank"
              rel="noopener noreferrer"
              aria-label={`Open pull request ${pullRequestLabel(task.prUrl)} on GitHub`}
              data-testid="pr-link"
            >
              {pullRequestLabel(task.prUrl)} ↗
            </a>
          </Button>
        )}
        {deploy && (
          <Badge variant={deploy.variant} data-testid="deploy-badge">
            {deploy.label}
          </Badge>
        )}
        {cardLabels(task).map((l) => (
          <Badge
            key={l}
            variant={isTypeLabel(l) ? TYPE_VARIANT[l.toLowerCase()] : 'secondary'}
            data-testid={
              isTypeLabel(l) ? 'type-label' : isProductLabel(l) ? 'product-label' : 'epic-label'
            }
          >
            {isEpicLabel(l) ? `Epic: ${epicName(l)}` : l}
          </Badge>
        ))}
        {task.commentCount > 0 && (
          <span className="text-xs text-muted">{pluralize(task.commentCount, 'comment')}</span>
        )}
      </div>
      {onWait && task.status !== TaskStatus.DONE && (
        <Button
          variant="ghost"
          size="sm"
          onClick={() => (task.wait ? void stopWaiting() : onWait(task))}
        >
          {task.wait ? 'Stop waiting' : 'Wait'}
        </Button>
      )}
      <FieldError>{waitError}</FieldError>
      {awaitingApproval && (
        <p className="text-xs text-warn" data-testid="approval-hint">
          Not approved for auto pickup. Edit and save its text in the app to approve it.
        </p>
      )}
      {task.pickupBlockReason && (
        <div className="space-y-2">
          <p className="text-xs text-warn" data-testid="pickup-block">
            Not picked up: {task.pickupBlockReason}
          </p>
          <Button
            variant="secondary"
            size="sm"
            disabled={retrying}
            onClick={() => void retryPickup()}
          >
            {retrying ? 'Retrying…' : 'Retry pickup'}
          </Button>
          <FieldError>{retryError}</FieldError>
        </div>
      )}
    </Card>
  )
}

export type { TaskCardProps }
