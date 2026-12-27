import { useLoaderData, useParams, type LoaderFunctionArgs } from 'react-router'
import { TaskList } from '../components/TaskList'
import { changeTask, loadTagList } from '../lib/taskList.server'

export const loader = (visit: LoaderFunctionArgs) => loadTagList(visit, 'project', visit.params)

export const action = changeTask

export default function ProjectPage() {
  const { name, list } = useLoaderData<typeof loader>()
  const { id } = useParams()
  return (
    <TaskList
      title={name}
      breadcrumb={[{ label: 'Lists', href: '/todos/lists' }, { label: name }]}
      path={`/todos/project/${id}`}
      data={list}
    />
  )
}
