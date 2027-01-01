import { Circle } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import { Select } from '@/components/ui/select'
import { SectionHeading } from '@/components/ui/section-heading'
import type { Schemas } from '../lib/api.server'
import { priorityShortcut } from '../lib/format'
import { sectionGroups } from '../lib/sectionGroups'
import type { TaskListData } from '../lib/taskList.server'
import { AddSection, SectionMenu } from './Sections'

type Section = Schemas['Section']
type Tag = Schemas['Tag']
type Task = Schemas['Task']

interface TaskBoardProps {
  title: string
  sections: Section[]
  /** The project the board belongs to. */
  projectId: string
  /** The address of the project list. */
  path: string
  data: TaskListData
  /** Open the add-section form after a refused add. */
  addSectionOpen?: boolean
}

interface BoardTaskProps {
  task: Task
  sections: Section[]
  labels: Tag[]
  boardPath: string
  listPath: string
}

function BoardTask({ task, sections, labels, boardPath, listPath }: BoardTaskProps) {
  const steps = task.subtasks.length
  const summary = [
    ...labels.filter((label) => task.labelIds.includes(label.id)).map((label) => `@${label.name}`),
    steps > 0 && `${task.subtasks.filter((subtask) => subtask.done).length}/${steps}`
  ]
    .filter(Boolean)
    .join(' · ')
  const anchor = `task-${task.id}`
  return (
    <Card id={anchor} variant="inset" padding="sm" className="scroll-mt-[40dvh] space-y-2">
      <div className="flex items-start gap-1">
        <form method="post" action={boardPath} className="shrink-0">
          <Input type="hidden" name="id" value={task.id} readOnly />
          <Input type="hidden" name="anchor" value={anchor} readOnly />
          <Button
            type="submit"
            name="intent"
            value="complete"
            variant="ghost"
            size="iconSm"
            aria-label={`Complete ${task.title}`}
          >
            <Circle aria-hidden className="size-5 text-muted" />
          </Button>
        </form>
        <Link
          href={`/task/${task.id}?from=${encodeURIComponent(listPath)}`}
          className="min-w-0 flex-1 py-1 break-words font-medium"
        >
          {task.title}
        </Link>
      </div>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted">
        <span>#{task.number}</span>
        {task.priority > 0 && (
          <Badge variant={task.priority >= 3 ? 'danger' : 'secondary'}>
            {priorityShortcut(task.priority)}
          </Badge>
        )}
        {summary && <span className="min-w-0 break-words">{summary}</span>}
      </div>
      <form method="post" action={boardPath} className="flex gap-1">
        <Input type="hidden" name="id" value={task.id} readOnly />
        <Input type="hidden" name="anchor" value={anchor} readOnly />
        <Select
          name="section"
          aria-label={`Section for ${task.title}`}
          defaultValue={task.sectionId ?? ''}
          className="min-w-0 flex-1"
        >
          <option value="">No section</option>
          {sections.map((section) => (
            <option key={section.id} value={section.id}>
              {section.name}
            </option>
          ))}
        </Select>
        <Button type="submit" name="intent" value="section" variant="secondary" size="sm">
          Move
        </Button>
      </form>
    </Card>
  )
}

/** A project's tasks grouped into its sections, with counts and a way to add a section. */
export function TaskBoard({
  title,
  sections,
  projectId,
  path,
  data,
  addSectionOpen
}: TaskBoardProps) {
  const { tasks, labels } = data
  const boardPath = `${path}?view=board`
  const columns = sectionGroups(tasks, sections)
  return (
    <div
      aria-label={`${title} board`}
      className="flex flex-col gap-4 sm:flex-row sm:items-start sm:overflow-x-auto sm:pb-4"
    >
      {columns.map((column) => (
        <section
          key={column.key}
          id={column.section ? `section-${column.section.id}` : undefined}
          aria-label={column.title}
          className="min-w-0 scroll-mt-4 space-y-2 rounded-2xl bg-surface p-2 sm:min-w-64 sm:flex-1"
        >
          <SectionHeading
            as="h3"
            level="eyebrow"
            className="px-1"
            actions={
              <>
                <Badge
                  variant="secondary"
                  aria-label={`${column.tasks.length} ${column.tasks.length === 1 ? 'task' : 'tasks'}`}
                >
                  {column.tasks.length}
                </Badge>
                {column.section && <SectionMenu section={column.section} />}
              </>
            }
          >
            {column.title}
          </SectionHeading>
          {column.tasks.length === 0 ? (
            <p className="px-1 text-xs text-muted">Nothing here.</p>
          ) : (
            <div className="space-y-2">
              {column.tasks.map((task) => (
                <BoardTask
                  key={task.id}
                  task={task}
                  sections={sections}
                  labels={labels}
                  boardPath={boardPath}
                  listPath={path}
                />
              ))}
            </div>
          )}
        </section>
      ))}
      <section aria-label="Add section" className="min-w-0 scroll-mt-4 sm:min-w-64 sm:flex-1">
        <Card variant="inset" padding="sm">
          <AddSection projectId={projectId} open={addSectionOpen} />
        </Card>
      </section>
    </div>
  )
}
