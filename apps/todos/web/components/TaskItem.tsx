import { CalendarClock, Circle } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import type { Schemas } from '../lib/api.server'
import { addDays, dueLabel, priorityShortcut } from '../lib/format'

type Tag = Schemas['Tag']

interface TaskItemProps {
  task: Schemas['Task']
  projects: Tag[]
  labels: Tag[]
  today: string
  /** The address of the list. */
  list: string
  /** The task to land on when this one leaves the list. */
  neighbour?: string
}

/** The small print: when, where, and how many of its steps are done. */
function details({ task, projects, labels, today }: TaskItemProps): string {
  const steps = task.subtasks.length
  return [
    dueLabel(task.dueDate ?? '', today),
    projects.find((p) => p.id === task.projectId)?.name,
    ...labels.filter((l) => task.labelIds.includes(l.id)).map((l) => `@${l.name}`),
    steps > 0 && `${task.subtasks.filter((s) => s.done).length}/${steps}`
  ]
    .filter(Boolean)
    .join(' · ')
}

/** One task: a tap on the circle completes it, on the title opens it, on the calendar moves it. */
export function TaskItem(props: TaskItemProps) {
  const { task, today, list, neighbour } = props
  const small = details(props)
  const overdue = task.dueDate !== undefined && task.dueDate < today
  return (
    // Without the script, the browser scrolls to an item: not to the very top of the screen.
    <GroupedListItem id={`task-${task.id}`} className="scroll-mt-[40dvh] p-0">
      <form
        method="post"
        action={list}
        data-keep-place
        className="flex min-w-0 flex-1 items-center gap-1 px-1"
      >
        <Input type="hidden" name="id" value={task.id} readOnly />
        <Input type="hidden" name="anchor" value={neighbour ? `task-${neighbour}` : ''} readOnly />
        <Button
          type="submit"
          name="intent"
          value="complete"
          variant="ghost"
          size="icon"
          aria-label={`Complete ${task.title}`}
          className="shrink-0"
        >
          <Circle aria-hidden className="size-6 text-muted" />
        </Button>
        <Link
          href={`/todos/task/${task.id}?from=${encodeURIComponent(list)}`}
          className="flex min-h-14 min-w-0 flex-1 flex-col justify-center py-2"
        >
          <span className="break-words font-medium">{task.title}</span>
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted">
            {overdue && <Badge variant="danger">Overdue</Badge>}
            {task.priority > 0 && (
              <Badge variant={task.priority >= 3 ? 'danger' : 'secondary'}>
                {priorityShortcut(task.priority)}
              </Badge>
            )}
            {small && <span className="min-w-0 break-words">{small}</span>}
          </span>
        </Link>
        {task.dueDate !== addDays(today, 1) && (
          <Button
            type="submit"
            name="intent"
            value="tomorrow"
            variant="ghost"
            size="icon"
            aria-label={`Move ${task.title} to tomorrow`}
            className="shrink-0"
          >
            <CalendarClock aria-hidden className="size-5 text-muted" />
          </Button>
        )}
      </form>
    </GroupedListItem>
  )
}
