import { useMemo, useState } from 'react'
import { ListTodo, Plus } from 'lucide-react'
import {
  useLabels,
  useProjects,
  useTasks,
  useTodoActions,
  type TaskViewName
} from '@/hooks/useTodos'
import type { Task } from '@/lib/gen/todos/v1/todos_pb'
import { localToday } from '@/lib/dates'
import AppSections from '@/components/AppSections'
import QuickAddSheet from '@/components/todos/QuickAddSheet'
import TaskDetailSheet from '@/components/todos/TaskDetailSheet'
import TaskRow from '@/components/todos/TaskRow'
import { Button } from '@/components/ui/button'
import { GroupedList } from '@/components/ui/grouped-list'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState } from '@/components/ui/states'

interface TasksClientProps {
  view: TaskViewName
  title: string
  description?: string
  projectId?: string
  labelId?: string
  /** Trail above the title, for a project or label page. */
  breadcrumb?: { label: string; href?: string }[]
}

export default function TasksClient({
  view,
  title,
  description,
  projectId,
  labelId,
  breadcrumb
}: TasksClientProps) {
  const today = localToday()
  const { data, error } = useTasks({ view, projectId, labelId, today })
  const { data: projectsData } = useProjects()
  const { data: labelsData } = useLabels()
  const actions = useTodoActions()
  const [quickAddOpen, setQuickAddOpen] = useState(false)
  const [openId, setOpenId] = useState('')

  const projectName = useMemo(
    () => new Map((projectsData?.projects ?? []).map((p) => [p.id, p.name])),
    [projectsData]
  )
  const labelName = useMemo(
    () => new Map((labelsData?.labels ?? []).map((l) => [l.id, l.name])),
    [labelsData]
  )
  const tasks = data?.tasks ?? []
  const open = tasks.find((t) => t.id === openId)

  const toggle = (task: Task) => void actions.setDone(task.id, !task.done)

  return (
    <PageContainer size="narrow">
      <PageHeader title={title} description={description} breadcrumb={breadcrumb} />
      <AppSections app="todos" />

      {error && !data && <ErrorState placement="page" what="tasks" />}
      {!error && !data && (
        <div className="space-y-px" aria-hidden>
          <Skeleton className="h-14 w-full" />
          <Skeleton className="h-14 w-full" />
          <Skeleton className="h-14 w-full" />
        </div>
      )}
      {data && tasks.length === 0 && (
        <EmptyState
          icon={ListTodo}
          action={<Button onClick={() => setQuickAddOpen(true)}>Add a task</Button>}
        >
          Nothing here.
        </EmptyState>
      )}
      {tasks.length > 0 && (
        <GroupedList aria-label={title}>
          {tasks.map((task) => (
            <TaskRow
              key={task.id}
              task={task}
              today={today}
              projectName={projectName.get(task.projectId) ?? ''}
              labelNames={task.labelIds.flatMap((id) => labelName.get(id) ?? [])}
              onToggle={toggle}
              onOpen={(t) => setOpenId(t.id)}
            />
          ))}
        </GroupedList>
      )}

      <Button
        size="icon"
        aria-label="Quick add task"
        onClick={() => setQuickAddOpen(true)}
        className="fixed right-[calc(1rem+env(safe-area-inset-right))] bottom-[calc(var(--tab-bar-height)+env(safe-area-inset-bottom)+1rem)] z-30 shadow-card lg:bottom-6"
      >
        <Plus aria-hidden className="size-5" />
      </Button>

      <QuickAddSheet open={quickAddOpen} onOpenChange={setQuickAddOpen} today={today} />
      {open && (
        <TaskDetailSheet
          task={open}
          projects={projectsData?.projects ?? []}
          labels={labelsData?.labels ?? []}
          onClose={() => setOpenId('')}
        />
      )}
    </PageContainer>
  )
}
