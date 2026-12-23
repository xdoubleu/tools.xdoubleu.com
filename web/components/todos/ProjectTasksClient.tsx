import { useRouteParams } from '@/hooks/navigation'
import { useLabels, useProjects } from '@/hooks/useTodos'
import TasksClient from '@/components/todos/TasksClient'

type ProjectTasksClientProps = { kind: 'project' | 'label' }

type TaskListRouteParams = { id: string }

/** Open tasks of one project or label, under a breadcrumb back to the lists. */
export default function ProjectTasksClient({ kind }: ProjectTasksClientProps) {
  const { id } = useRouteParams<TaskListRouteParams>()
  const projects = useProjects()
  const labels = useLabels()
  const name =
    kind === 'project'
      ? projects.data?.projects.find((p) => p.id === id)?.name
      : labels.data?.labels.find((l) => l.id === id)?.name

  return (
    <TasksClient
      view="all"
      title={name ?? (kind === 'project' ? 'Project' : 'Label')}
      projectId={kind === 'project' ? id : undefined}
      labelId={kind === 'label' ? id : undefined}
      breadcrumb={[{ label: 'Projects and labels', href: '/todos/lists' }, { label: name ?? '' }]}
    />
  )
}
