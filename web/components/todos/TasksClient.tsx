import { useCallback, useMemo, useState } from 'react'
import { ListTodo, Plus } from 'lucide-react'
import {
  useLabels,
  useProjects,
  useTasks,
  useTodoActions,
  type TaskViewName
} from '@/hooks/useTodos'
import type { Task } from '@/lib/gen/todos/v1/todos_pb'
import { useTodoShortcuts } from '@/hooks/useTodoShortcuts'
import { localToday } from '@/lib/dates'
import { addDays, type SwipeAction } from '@/lib/todos/format'
import AppSections from '@/components/AppSections'
import QuickAddSheet from '@/components/todos/QuickAddSheet'
import ShortcutsSheet from '@/components/todos/ShortcutsSheet'
import TaskDetailSheet from '@/components/todos/TaskDetailSheet'
import TaskRow from '@/components/todos/TaskRow'
import { Button } from '@/components/ui/button'
import { GroupedList } from '@/components/ui/grouped-list'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState } from '@/components/ui/states'
import { UndoToast } from '@/components/ui/undo-toast'

type TaskBreadcrumb = { label: string; href?: string }

interface TasksClientProps {
  view: TaskViewName
  title: string
  description?: string
  projectId?: string
  labelId?: string
  /** Trail above the title, for a project or label page. */
  breadcrumb?: TaskBreadcrumb[]
}

type UndoAction = { key: string; message: string; run: () => void }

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
  const [helpOpen, setHelpOpen] = useState(false)
  const [selectedId, setSelectedId] = useState('')
  // The key remounts the toast, so a repeat message restarts its dismiss timer.
  const [undo, setUndo] = useState<UndoAction | null>(null)
  const dismissUndo = useCallback(() => setUndo(null), [])
  const showUndo = (message: string, run: () => void) =>
    setUndo({ key: crypto.randomUUID(), message, run })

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

  /** The task's editable fields, without the server-owned subtasks and done. */
  const editable = (task: Task) => ({
    id: task.id,
    title: task.title,
    description: task.description,
    projectId: task.projectId,
    dueDate: task.dueDate,
    deadline: task.deadline,
    priority: task.priority,
    recur: task.recur,
    labelIds: task.labelIds
  })

  const swipe = (task: Task, action: NonNullable<SwipeAction>) => {
    if (action === 'complete') {
      const done = !task.done
      void actions.setDone(task.id, done)
      showUndo(
        done ? 'Task completed' : 'Task reopened',
        () => void actions.setDone(task.id, task.done)
      )
      return
    }
    const fields = editable(task)
    void actions.updateTask({ ...fields, dueDate: addDays(today, 1) })
    showUndo(
      'Moved to tomorrow',
      () => void actions.updateTask({ ...fields, dueDate: task.dueDate })
    )
  }

  const move = (step: 1 | -1) => {
    if (tasks.length === 0) return
    const at = tasks.findIndex((t) => t.id === selectedId)
    const next = at < 0 ? (step === 1 ? 0 : tasks.length - 1) : at + step
    setSelectedId(tasks[Math.min(Math.max(next, 0), tasks.length - 1)].id)
  }

  useTodoShortcuts(!quickAddOpen && !openId && !helpOpen, (action) => {
    const selected = tasks.find((t) => t.id === selectedId)
    if (action === 'quickAdd') setQuickAddOpen(true)
    else if (action === 'help') setHelpOpen(true)
    else if (action === 'next') move(1)
    else if (action === 'prev') move(-1)
    else if (action === 'clear') setSelectedId('')
    else if (action === 'open' && selected) setOpenId(selected.id)
    else if (action === 'complete' && selected) swipe(selected, 'complete')
  })

  return (
    <PageContainer>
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
              selected={task.id === selectedId}
              projectName={projectName.get(task.projectId) ?? ''}
              labelNames={task.labelIds.flatMap((id) => labelName.get(id) ?? [])}
              onToggle={toggle}
              onOpen={(t) => setOpenId(t.id)}
              onSwipe={swipe}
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

      {undo && (
        <UndoToast
          key={undo.key}
          message={undo.message}
          onUndo={() => {
            undo.run()
            setUndo(null)
          }}
          onDismiss={dismissUndo}
        />
      )}
      <ShortcutsSheet open={helpOpen} onOpenChange={setHelpOpen} />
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
