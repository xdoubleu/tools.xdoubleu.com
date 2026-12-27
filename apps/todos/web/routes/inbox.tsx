import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { TaskList } from '../components/TaskList'
import { changeTask, loadTaskList } from '../lib/taskList.server'

export const loader = (visit: LoaderFunctionArgs) => loadTaskList(visit, { view: 'inbox' })

export const action = changeTask

export default function InboxPage() {
  const data = useLoaderData<typeof loader>()
  return <TaskList title="Inbox" path="/todos" data={data} />
}
