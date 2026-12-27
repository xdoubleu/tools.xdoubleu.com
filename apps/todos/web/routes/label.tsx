import { useLoaderData, useParams, type LoaderFunctionArgs } from 'react-router'
import { TaskList } from '../components/TaskList'
import { changeTask, loadTagList } from '../lib/taskList.server'

export const loader = (visit: LoaderFunctionArgs) => loadTagList(visit, 'label', visit.params)

export const action = changeTask

export default function LabelPage() {
  const { name, list } = useLoaderData<typeof loader>()
  const { id } = useParams()
  return (
    <TaskList
      title={name}
      breadcrumb={[{ label: 'Lists', href: '/lists' }, { label: name }]}
      path={`/label/${id}`}
      data={list}
    />
  )
}
