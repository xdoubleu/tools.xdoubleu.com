import { ListTodo } from 'lucide-react'
import { AppFrame } from '@platform/components/AppFrame'
import { type BreadcrumbItem } from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import { GroupedList } from '@/components/ui/grouped-list'
import { Link } from '@/components/ui/link'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { cn } from '@/lib/cn'
import { todos } from '../app'
import type { TaskListData } from '../lib/taskList.server'
import { TaskItem } from './TaskItem'
import { UndoNotice } from './UndoNotice'

interface TaskListProps {
  title: string
  description?: string
  breadcrumb?: BreadcrumbItem[]
  /** The address of the page. */
  path: string
  data: TaskListData
}

/** A page with a list of open tasks. */
export function TaskList({ title, description, breadcrumb, path, data }: TaskListProps) {
  const { tasks, projects, labels, notice, today } = data
  return (
    <AppFrame app={todos} current={path}>
      <title>{title}</title>
      <PageHeader title={title} description={description} breadcrumb={breadcrumb} />
      {tasks.length === 0 ? (
        <EmptyState
          icon={ListTodo}
          action={
            <Button asChild>
              <Link href="/todos/new">Add a task</Link>
            </Button>
          }
        >
          Nothing here.
        </EmptyState>
      ) : (
        // Room below, so the notice never covers the last task.
        <GroupedList aria-label={title} className={cn(notice && 'mb-20')}>
          {tasks.map((task, i) => (
            <TaskItem
              key={task.id}
              task={task}
              projects={projects}
              labels={labels}
              today={today}
              list={path}
              neighbour={(tasks[i + 1] ?? tasks[i - 1])?.id}
            />
          ))}
        </GroupedList>
      )}
      {notice && <UndoNotice notice={notice} list={path} />}
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
