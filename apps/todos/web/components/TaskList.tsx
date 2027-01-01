import { ListTodo } from 'lucide-react'
import { type ReactNode } from 'react'
import { AppFrame } from '@platform/components/AppFrame'
import { UndoNotice } from '@platform/components/UndoNotice'
import { type BreadcrumbItem } from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import { GroupedList } from '@/components/ui/grouped-list'
import { Link } from '@/components/ui/link'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { cn } from '@/lib/cn'
import { todos } from '../app'
import type { Schemas } from '../lib/api.server'
import type { TaskListData } from '../lib/taskList.server'
import { TaskBoard } from './TaskBoard'
import { TaskItem } from './TaskItem'
import { useTaskListKeys } from './useTaskListKeys'

interface TaskListProps {
  title: string
  description?: string
  breadcrumb?: BreadcrumbItem[]
  /** The address of the page. */
  path: string
  data: TaskListData
  /** The sections of a project, for the board and the list's small print. */
  sections?: Schemas['Section'][]
  view?: 'list' | 'board'
  /** Controls in the page header, such as the list and board switch. */
  actions?: ReactNode
  /** Content above the tasks, such as the project's section settings. */
  before?: ReactNode
}

/** A page with a list of open tasks, or a project's board. */
export function TaskList({
  title,
  description,
  breadcrumb,
  path,
  data,
  sections = [],
  view = 'list',
  actions,
  before
}: TaskListProps) {
  const { tasks, projects, labels, notice, today } = data
  const selected = useTaskListKeys(tasks, path)
  const noticePage = view === 'board' ? `${path}?view=board` : path
  return (
    <AppFrame app={todos} current={path}>
      <title>{title}</title>
      <PageHeader
        title={title}
        description={description}
        breadcrumb={breadcrumb}
        actions={actions}
      />
      {before}
      {view === 'board' ? (
        <TaskBoard title={title} sections={sections} path={path} data={data} />
      ) : tasks.length === 0 ? (
        <EmptyState
          icon={ListTodo}
          action={
            <Button asChild>
              <Link href="/new">Add a task</Link>
            </Button>
          }
        >
          Nothing here.
        </EmptyState>
      ) : (
        // Room below, so the notice never covers the last task.
        <GroupedList aria-label={title} data-todos-list className={cn(notice && 'mb-20')}>
          {tasks.map((task, i) => (
            <TaskItem
              key={task.id}
              task={task}
              projects={projects}
              labels={labels}
              sections={sections}
              today={today}
              list={path}
              neighbour={(tasks[i + 1] ?? tasks[i - 1])?.id}
              current={selected === i}
            />
          ))}
        </GroupedList>
      )}
      {notice && (
        <UndoNotice
          message={notice.message}
          page={noticePage}
          undo={notice.undo}
          fields={{ id: notice.taskId, due: notice.due, anchor: `task-${notice.taskId}` }}
        />
      )}
    </AppFrame>
  )
}
