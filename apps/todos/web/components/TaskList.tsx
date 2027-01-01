import { ListTodo } from 'lucide-react'
import { type ReactNode } from 'react'
import { useActionData, useLocation } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { UndoNotice } from '@platform/components/UndoNotice'
import { Alert } from '@/components/ui/alert'
import { type BreadcrumbItem } from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import { GroupedList } from '@/components/ui/grouped-list'
import { Link } from '@/components/ui/link'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { cn } from '@/lib/cn'
import { todos } from '../app'
import type { Schemas } from '../lib/api.server'
import { sectionGroups, type SectionGroup } from '../lib/sectionGroups'
import type { TaskListData } from '../lib/taskList.server'
import { QuickAdd } from './QuickAdd'
import { AddSection, SectionMenu } from './Sections'
import { TaskBoard } from './TaskBoard'
import { TaskItem } from './TaskItem'
import { useTaskListKeys } from './useTaskListKeys'

type Section = Schemas['Section']

interface ActionAttempt {
  error?: string
  line?: string
  kind?: 'section'
  intent?: string
}

interface TaskListProps {
  title: string
  description?: string
  breadcrumb?: BreadcrumbItem[]
  /** The address of the page. */
  path: string
  data: TaskListData
  /** The project whose tasks these are; sections can be added only to one. */
  projectId?: string
  /** The sections of a project, for the board and the grouped list. */
  sections?: Section[]
  view?: 'list' | 'board'
  /** Controls in the page header, such as the list and board switch. */
  actions?: ReactNode
}

interface TaskRowsProps {
  title: string
  tasks: Schemas['Task'][]
  ordered: Schemas['Task'][]
  projects: Schemas['Tag'][]
  labels: Schemas['Tag'][]
  sections: Section[]
  today: string
  list: string
  selected: number
  className?: string
}

function TaskRows({
  title,
  tasks,
  ordered,
  projects,
  labels,
  sections,
  today,
  list,
  selected,
  className
}: TaskRowsProps) {
  const index = new Map(ordered.map((task, i) => [task.id, i]))
  return (
    <GroupedList aria-label={title} data-todos-list className={className}>
      {tasks.map((task) => {
        const at = index.get(task.id) ?? -1
        return (
          <TaskItem
            key={task.id}
            task={task}
            projects={projects}
            labels={labels}
            sections={sections}
            today={today}
            list={list}
            neighbour={(ordered[at + 1] ?? ordered[at - 1])?.id}
            current={selected === at}
          />
        )
      })}
    </GroupedList>
  )
}

interface GroupsProps {
  groups: SectionGroup[]
  ordered: Schemas['Task'][]
  data: TaskListData
  sections: Section[]
  list: string
  selected: number
}

function GroupedSections({ groups, ordered, data, sections, list, selected }: GroupsProps) {
  const { projects, labels, today, notice } = data
  return (
    <div className="space-y-6">
      {groups.map((group) => (
        <section
          key={group.key}
          id={group.section ? `section-${group.section.id}` : undefined}
          aria-label={group.title}
          className="scroll-mt-4 space-y-2"
        >
          <SectionHeading
            level="section"
            as="h2"
            actions={group.section ? <SectionMenu section={group.section} /> : undefined}
          >
            {group.title}
          </SectionHeading>
          {group.tasks.length > 0 && (
            <TaskRows
              title={group.title}
              tasks={group.tasks}
              ordered={ordered}
              projects={projects}
              labels={labels}
              sections={sections}
              today={today}
              list={list}
              selected={selected}
              className={cn(notice && 'mb-20')}
            />
          )}
        </section>
      ))}
    </div>
  )
}

/** A page with a list of open tasks, or a project's board. */
export function TaskList({
  title,
  description,
  breadcrumb,
  path,
  data,
  projectId,
  sections = [],
  view = 'list',
  actions
}: TaskListProps) {
  const { tasks, projects, labels, notice, today } = data
  const location = useLocation()
  const attempt = useActionData<ActionAttempt>()
  const sectionError = attempt?.kind === 'section' ? attempt.error : undefined
  const quickError = attempt && attempt.kind === undefined ? attempt.error : undefined
  const addSectionOpen = attempt?.kind === 'section' && attempt.intent === 'add'
  const groups = sectionGroups(tasks, sections)
  const grouped = sections.length > 0
  const listGroups = groups.filter((group) => group.section || group.tasks.length > 0)
  const ordered = grouped ? groups.flatMap((group) => group.tasks) : tasks
  const selected = useTaskListKeys(ordered, path)
  const noticePage = view === 'board' ? `${path}?view=board` : path
  const resetKey = `${location.key}:${tasks.map((task) => task.id).join(',')}`
  return (
    <AppFrame app={todos} current={path} wide={view === 'board'}>
      <title>{title}</title>
      <PageHeader
        title={title}
        description={description}
        breadcrumb={breadcrumb}
        actions={actions}
      />
      {sectionError && (
        <Alert tone="danger" className="mb-4">
          {sectionError}
        </Alert>
      )}
      {view === 'board' ? (
        <TaskBoard
          title={title}
          sections={sections}
          projectId={projectId ?? ''}
          path={path}
          data={data}
          addSectionOpen={addSectionOpen}
        />
      ) : (
        <>
          <QuickAdd key={resetKey} line={attempt?.line} error={quickError} />
          {grouped ? (
            <>
              <GroupedSections
                groups={listGroups}
                ordered={ordered}
                data={data}
                sections={sections}
                list={path}
                selected={selected}
              />
              {projectId && <AddSection projectId={projectId} open={addSectionOpen} />}
            </>
          ) : tasks.length === 0 ? (
            <>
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
              {projectId && (
                <div className="mt-6">
                  <AddSection projectId={projectId} open={addSectionOpen} />
                </div>
              )}
            </>
          ) : (
            <>
              <TaskRows
                title={title}
                tasks={ordered}
                ordered={ordered}
                projects={projects}
                labels={labels}
                sections={sections}
                today={today}
                list={path}
                selected={selected}
                className={cn(notice && 'mb-20')}
              />
              {projectId && (
                <div className="mt-6">
                  <AddSection projectId={projectId} open={addSectionOpen} />
                </div>
              )}
            </>
          )}
        </>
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
