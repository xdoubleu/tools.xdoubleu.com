import { CalendarClock, Circle, CircleCheck } from 'lucide-react'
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
  sections?: Schemas['Section'][]
  today: string
  /** The address of the list. */
  list: string
  /** The task to land on when this one leaves the list. */
  neighbour?: string
}

/** The small print: when, where, and how many of its steps are done. */
function details({ task, projects, labels, sections = [], today }: TaskItemProps): string {
  const steps = task.subtasks.length
  return [
    `#${task.number}`,
    dueLabel(task.dueDate ?? '', today),
    projects.find((p) => p.id === task.projectId)?.name,
    sections.find((s) => s.id === task.sectionId)?.name,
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
  const canMoveToTomorrow = task.dueDate !== addDays(today, 1)
  return (
    // Without the script, the browser scrolls to an item: not to the very top of the screen.
    <GroupedListItem
      id={`task-${task.id}`}
      data-task-row
      className="relative scroll-mt-[40dvh] overflow-hidden p-0 aria-[current=true]:ring-2 aria-[current=true]:ring-inset aria-[current=true]:ring-accent"
    >
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 flex items-center justify-between text-sm font-medium text-white"
      >
        <span className="flex h-full flex-1 items-center gap-2 bg-success px-4">
          <CheckIcon />
          Done
        </span>
        <span className="flex h-full flex-1 items-center justify-end gap-2 bg-accent px-4">
          Tomorrow
          <CalendarClock className="size-4" />
        </span>
      </div>
      <form
        method="post"
        action={list}
        data-keep-place
        data-swipe-content={canMoveToTomorrow ? 'both' : 'complete'}
        className="relative flex min-w-0 flex-1 touch-pan-y items-center gap-1 bg-card px-1 transition-transform duration-settle ease-spring motion-reduce:transition-none"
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
        {canMoveToTomorrow && (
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

function CheckIcon() {
  return <CircleCheck className="size-4" />
}
