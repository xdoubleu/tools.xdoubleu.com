import type { Task } from '@/lib/gen/todos/v1/todos_pb'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import SwipeRow from '@/components/todos/SwipeRow'
import { cn } from '@/lib/cn'
import { dueLabel, priorityShortcut, type SwipeAction } from '@/lib/todos/format'

interface TaskRowProps {
  task: Task
  today: string
  /** Keyboard selection. */
  selected?: boolean
  projectName: string
  labelNames: string[]
  onToggle: (task: Task) => void
  onOpen: (task: Task) => void
  onSwipe: (task: Task, action: NonNullable<SwipeAction>) => void
}

export default function TaskRow({
  task,
  today,
  selected = false,
  projectName,
  labelNames,
  onToggle,
  onOpen,
  onSwipe
}: TaskRowProps) {
  const due = dueLabel(task.dueDate, today)
  const overdue = !task.done && task.dueDate !== '' && task.dueDate < today
  const doneSubtasks = task.subtasks.filter((s) => s.done).length
  const meta = [
    due,
    projectName,
    ...labelNames.map((n) => `@${n}`),
    task.subtasks.length > 0 ? `${doneSubtasks}/${task.subtasks.length}` : ''
  ].filter(Boolean)

  return (
    <SwipeRow
      selected={selected}
      completeLabel={task.done ? 'Reopen' : 'Done'}
      rescheduleLabel="Tomorrow"
      onSwipe={(action) => onSwipe(task, action)}
    >
      <Checkbox
        id={`task-${task.id}`}
        checked={task.done}
        onChange={() => onToggle(task)}
        label={<span className="sr-only">Complete {task.title}</span>}
      />
      <Button
        type="button"
        variant="ghost"
        onClick={() => onOpen(task)}
        className="h-auto min-h-11 min-w-0 flex-1 flex-col items-start justify-center py-2 text-left font-normal"
      >
        <span
          className={cn(
            'max-w-full truncate text-sm font-medium',
            task.done && 'text-muted line-through'
          )}
        >
          {task.title}
        </span>
        {meta.length > 0 && (
          <span className="max-w-full truncate text-xs text-muted">{meta.join(' · ')}</span>
        )}
      </Button>
      {overdue && <Badge variant="danger">Overdue</Badge>}
      {task.priority > 0 && (
        <Badge variant={task.priority >= 3 ? 'danger' : 'secondary'}>
          {priorityShortcut(task.priority)}
        </Badge>
      )}
    </SwipeRow>
  )
}
